"""Conservative, dependency-free reader for the catalogue's indented workflows.

The Go action parses YAML fully. Local tooling recognizes the repository's fixed
job/step layout; unsupported layouts select all rather than omit qualification.
"""
import json
import re
import subprocess


def parse(text):
    lines = text.splitlines()
    if 'jobs:' not in lines or any(re.match(r'^\s*-\s*\{', line) for line in lines):
        return None
    jobs = {}
    name = None
    jobs_index = lines.index('jobs:')
    for index, line in enumerate(lines):
        match = re.match(r'^  ([a-z][a-z0-9_-]*):\s*$', line)
        if match and index > jobs_index:
            name = match[1]
            jobs[name] = []
        elif name:
            jobs[name].append(line)
    if 'test' not in jobs:
        return None
    context, steps, current = [], [], None
    for line in jobs['test']:
        if line.startswith('      - '):
            current = [line]
            steps.append(current)
        elif current is not None:
            current.append(line)
        else:
            context.append(line)
    def normalize(rows):
        return '\n'.join(line.rstrip() for line in rows if line.strip() and not line.lstrip().startswith('#'))
    globals_ = []
    keep = False
    for line in lines[:lines.index('jobs:')]:
        if re.match(r'^[a-zA-Z]', line):
            keep = any(line.startswith(key+':') for key in ('env', 'defaults', 'permissions'))
        if keep:
            globals_.append(line)
    return normalize(globals_), normalize(jobs.get('build', [])), normalize(context), [normalize(step) for step in steps]


def applies(step, image):
    condition = re.search(r'^        if:\s*(.*)$', step, re.M)
    if not condition:
        return True
    value = condition[1].strip().strip('"')
    value = value.removeprefix('${{').removesuffix('}}').strip()
    match = re.fullmatch(r"matrix\.image == '([^']+)'", value)
    if match:
        return match[1] == image
    match = re.fullmatch(r"contains\(fromJSON\('([^']+)'\), matrix\.image\)", value)
    if match:
        try:
            names = json.loads(match[1])
            if isinstance(names, list) and all(isinstance(name, str) for name in names):
                return image in names
        except ValueError:
            pass
    return True


def suite_steps(path):
    text = path.read_text()
    steps = re.split(r'^  - ', text, flags=re.M)[1:]
    if not steps or any(not re.search(r'^\s*uses:\s*\S+', step, re.M) for step in steps):
        return None
    return steps


def select(root, actions, paths, before, build_dependency):
    selected = set()
    if (root / '.github/workflows/development.yaml').is_file():
        if any(not p.endswith(('.md', '.markdown')) and p.startswith(
                ('.github/workflows/', 'tests/fixtures/', 'workflow/catalog-native/', 'composites/catalog/oci/'))
               for p in paths):
            selected.update(actions)
        workflow_path = 'templates/catalog/image.yml'
    else:
        workflow_path = '.github/workflows/image.yml' if (root / '.github/workflows/image.yml').exists() else '.github/workflows/main.yml'
    source = root / workflow_path
    current = parse(source.read_text()) if source.exists() else None
    if current is None:
        if any((source.exists() or p.startswith(('.github/workflows/', 'tests/fixtures/'))) and not p.endswith(('.md', '.markdown')) for p in paths):
            selected.update(actions)
        return selected
    changed = workflow_path in paths
    previous = None
    if changed and re.fullmatch('[a-f0-9]{40}', before):
        result = subprocess.run(['git', 'show', before+':'+workflow_path], cwd=root, capture_output=True, text=True)
        if result.returncode == 0:
            previous = parse(result.stdout)
    for directory, image in actions.items():
        steps = [step for step in current[3] if applies(step, image)]
        old = [step for step in previous[3] if applies(step, image)] if previous else []
        if changed and (previous is None or current[:3] != previous[:3] or steps != old):
            selected.add(directory)
        suite = root / directory / 'tests/action.yml'
        if suite.is_file():
            native = suite_steps(suite)
            if not native:
                selected.add(directory)
                continue
            steps.extend(native)
            if any('uses: ./workflow/catalog-native/protocol' in step for step in native):
                fixtures = suite_steps(root / 'workflow/catalog-native/protocol/action.yml')
                if not fixtures:
                    selected.add(directory)
                    continue
                steps.extend(fixtures)
        for step in steps + old:
            if re.search(r'^        id:\s*security-', step, re.M) and re.search(r'^        continue-on-error:\s*true\s*$', step, re.M):
                continue
            match = re.search(r'^\s*(?:- )?uses:\s*([^\s]+)', step, re.M)
            helper = match[1].removeprefix('./') if match and match[1].startswith('./') else ''
            if helper and 'steps/' + helper in actions:
                helper = 'steps/' + helper
            if helper.startswith(('.candidate-actions/', 'workflow/catalog-native/')):
                helper = ''
            recipe = re.search(r'^\s*containerfile:\s*([\w./-]+)/Containerfile\s*$', step, re.M)
            if helper in ('oci/build-image', 'steps/oci/build-image') and recipe:
                harness = recipe[1]
                if 'steps/' + harness in actions:
                    harness = 'steps/' + harness
                if (root / harness / 'Containerfile').is_file() and any(
                        p.startswith(harness + '/') or build_dependency(root, harness, p) for p in paths):
                    selected.add(directory)
            for path in paths:
                if path.startswith('tests/fixtures/'):
                    references = re.findall(r'tests/fixtures/[A-Za-z0-9_./-]+', step)
                    if any(path == p.rstrip('/') or path.startswith(p.rstrip('/')+'/') for p in references):
                        selected.add(directory)
                if path.endswith(('.md', '.markdown')) or path in ('.containerignore', '.dockerignore'):
                    continue
                if helper and (path.startswith(helper+'/') or build_dependency(root, helper, path)):
                    selected.add(directory)
    return selected
