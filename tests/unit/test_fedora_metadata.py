from pathlib import Path
import subprocess
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / "shared/fedora-metadata.sh"


class FedoraMetadata(unittest.TestCase):
    def test_refresh_before_install(self):
        for failures in (0, 1, 3):
            with self.subTest(failures=failures), tempfile.TemporaryDirectory() as tmp:
                root = Path(tmp)
                for name, body in {
                    "sleep": 'echo "delay $1" >> calls',
                    "dnf": """echo "$*" >> calls
case "$*" in
    "clean metadata") exit 0 ;;
    "--refresh makecache")
        n=0
        if [ -f count ]; then read -r n < count; fi
        echo "$((n + 1))" > count
        if [ "$n" -lt "$FAILURES" ]; then exit 23; fi ;;
    *) exit 99 ;;
esac""",
                }.items():
                    tool = root / name
                    tool.write_text("#!/bin/sh\n" + body + "\n")
                    tool.chmod(0o755)
                result = subprocess.run(
                    ["/bin/sh", SCRIPT], cwd=root,
                    env={"PATH": tmp, "FAILURES": str(failures)},
                )
                self.assertEqual(result.returncode, 23 if failures == 3 else 0)
                calls = (root / "calls").read_text().splitlines()
                self.assertEqual(calls.count("--refresh makecache"), min(failures + 1, 3))
                self.assertEqual(calls.count("clean metadata"), min(failures, 2))
                self.assertEqual(calls[-1], "--refresh makecache")
