"""The original Python tar/gzip serialization is part of the OCI byte contract."""
import gzip
import io
from pathlib import Path
import subprocess
import sys
import tarfile


def git(*args):
    return subprocess.check_output(['git', *args], text=True)


def sources(name, revision):
    for row in git("ls-tree", "-rz", revision, "--", name).split("\0"):
        if not row:
            continue
        meta, path = row.split("\t", 1)
        mode, _, oid = meta.split()
        if mode not in ("100644", "100755"):
            raise ValueError(f"Unexpected file type: {path}")
        yield path, int(mode[-3:], 8), subprocess.check_output(["git", "cat-file", "blob", oid])


def build(path, name, revision="HEAD"):
    with path.open("wb") as stream, gzip.GzipFile(filename="", fileobj=stream, mode="wb", mtime=0) as zipped:
        with tarfile.open(fileobj=zipped, mode="w") as archive:
            for filename, mode, content in sources(name, revision):
                entry = tarfile.TarInfo(filename)
                entry.mode, entry.size = mode, len(content)
                archive.addfile(entry, io.BytesIO(content))


if __name__ == "__main__":
    build(Path(sys.argv[2]), sys.argv[1])
