#!/usr/bin/env python3
"""Validate native actions and the narrowly scoped Buildah composite exception."""
from pathlib import Path
import re
import os

import yaml


class UniqueLoader(yaml.SafeLoader):
    pass


def mapping(loader, node, deep=False):
    result = {}
    for key_node, value_node in node.value:
        key = loader.construct_object(key_node, deep=deep)
        if key in result:
            raise ValueError(f"duplicate YAML key: {key}")
        result[key] = loader.construct_object(value_node, deep=deep)
    return result


UniqueLoader.add_constructor(yaml.resolver.BaseResolver.DEFAULT_MAPPING_TAG, mapping)


def validate(path):
    data = yaml.load(path.read_text(), Loader=UniqueLoader)
    for name in ("name", "description"):
        if not isinstance(data.get(name), str) or not data[name]:
            raise ValueError(f"{path}: {name} must be a non-empty string")
    unknown = set(data) - {"name", "description", "author", "inputs", "outputs", "runs", "branding"}
    if unknown:
        raise ValueError(f"{path}: unknown metadata fields {unknown}")
    runs = data["runs"]
    builder = path.parent.name == 'build-image'
    composite = runs.get('using') == 'composite' and not builder
    if path == Path('steps/workflow/test-build-artifact/kvm/action.yml'):
        steps = runs.get('steps', [])
        if (not composite or len(steps) != 1 or steps[0].get('shell') != 'bash'
                or steps[0].get('run') != 'bash "$GITHUB_ACTION_PATH/boot.sh"'
                or not path.with_name('boot.sh').is_file()):
            raise ValueError(f'{path}: expected the dedicated KVM launcher')
    elif builder:
        if runs.get('using') != 'composite' or len(runs.get('steps', [])) != 1:
            raise ValueError(f'{path}: Buildah requires the qualified launcher')
        env = runs['steps'][0]['env']
        if not env['BUILDER_IMAGE'].startswith('docker://'):
            raise ValueError(f'{path}: invalid builder image or operation')
    elif composite:
        if not runs.get('steps'):
            raise ValueError(f'{path}: composite must assemble operations')
        for step in runs['steps']:
            if 'run' in step or not isinstance(step.get('uses'), str):
                raise ValueError(f'{path}: orchestration composites must use actions')
            native_candidate = ((path.is_relative_to('workflow/catalog-native') or
                                 path.parent == Path('workflow/catalog-promote') or
                                 path.match('steps/*/*/tests/action.yml'))
                                and step['uses'].startswith('./.candidate-actions/'))
            if step['uses'].startswith('./') and not native_candidate and not (Path(step['uses']) / 'action.yml').is_file():
                raise ValueError(f'{path}: missing local action {step["uses"]}')
    elif runs.get("using") != "docker" or not (runs.get("image", "").startswith("docker://") or
            (os.environ.get("ALLOW_SOURCE_ACTIONS") == "true" and runs.get("image") in ("Containerfile", "Dockerfile"))):
        raise ValueError(f"{path}: must be a native prebuilt Docker action")
    environment_inputs = set(runs.get('env', {}).values())
    if not builder and not composite and runs.get('args', []) != ['--'+name+'=${{ inputs.'+name+' }}' for name in data.get('inputs', {}) if '${{ inputs.'+name+' }}' not in environment_inputs]:
        raise ValueError(f'{path}: each input must be forwarded as an explicit named argument')
    alias = path.match('steps/*/*/action.yml') and not (path.parent / 'Containerfile').exists()
    if alias:
        owner = path.relative_to('steps')
        original = yaml.load(owner.read_text(), Loader=UniqueLoader)
        if not builder:
            if not re.fullmatch(r'docker://.+@sha256:[a-f0-9]{64}', runs['image']):
                raise ValueError(f'{path}: interface needs immutable digest')
            original['runs']['image'] = runs['image']
        if original != data:
            raise ValueError(f'{path}: interface differs from {owner}')
    if path.is_relative_to('composites'):
        if not composite:
            raise ValueError(f'{path}: expected a composite')
        for step in runs['steps']:
            if path.is_relative_to('composites/catalog') and re.fullmatch(
                    r'tdesaules/github-actions/workflow/catalog-(?:native|promote|release-assets)@[a-f0-9]{40}',step['uses']):
                continue
            if not re.fullmatch(r'(?:tdesaules/github-actions/steps/[a-z0-9/-]+|actions/(?:checkout|upload-artifact|download-artifact|create-github-app-token))@[a-f0-9]{40}',step['uses']):
                raise ValueError(f'{path}: expected a pinned catalog step or official infrastructure action')
    legacy = not path.is_relative_to('steps') and (Path('steps') / path).with_name('Containerfile').is_file()
    if legacy and path.read_bytes() != (Path('steps') / path).read_bytes():
        raise ValueError(f'{path}: stale compatibility metadata')
    for filename in (() if composite or alias or legacy else ('Containerfile', 'main.go')):
        if not (path.parent / filename).is_file():
            raise ValueError(f'{path}: action must own {filename}')
    for field in ("inputs", "outputs"):
        for name, spec in data.get(field, {}).items():
            if not re.fullmatch(r"[a-z][a-z0-9_-]*", name):
                raise ValueError(f"{path}: invalid {field} name: {name}")
            if not isinstance(spec.get("description"), str) or not spec["description"]:
                raise ValueError(f"{path}: undocumented {field}: {name}")
            if field == "inputs":
                if "required" in spec and not isinstance(spec["required"], bool):
                    raise ValueError(f"{path}: required must be boolean")
                if "default" in spec and not isinstance(spec["default"], str):
                    raise ValueError(f"{path}: defaults must be strings (quote boolean/numeric values)")
    return data


if __name__ == "__main__":
    paths = sorted([*Path('steps').glob('*/*/action.yml'), *Path('composites').rglob('action.yml'), *Path('oci').glob('*/action.yml'), *Path('security').glob('*/action.yml'), *Path('check').glob('*/action.yml'), *Path('lint').glob('*/action.yml'), *Path('workflow').glob('*/action.yml'), *Path('maintenance').glob('*/action.yml')])
    paths.extend(Path('steps').glob('*/*/tests/action.yml'))
    paths.append(Path('steps/workflow/test-build-artifact/kvm/action.yml'))
    paths.extend(Path('workflow/catalog-native').glob('*/**/action.yml'))
    for path in paths:
        validate(path)
    print(f"Validated {len(paths)} action metadata files (native tools and qualified Buildah launchers)")
