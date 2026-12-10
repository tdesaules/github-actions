# New binary archive

Package `.build/binary/<arch>/<package.name>` from the previous compilation in
the same job. Only committed regular resources enter the archive. Files and
Viewer have their own desktop IDs and install notes; other packages receive the
binary and lockfile. The archive, checksum and `tested: false` receipt are the
handoff to the independent test job. See `action.yml` for output paths.
