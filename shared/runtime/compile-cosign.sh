#!/bin/sh
set -eu
sh shared/runtime/compile-tool.sh github.com/sigstore/cosign/v3 v3.1.7 h1:8ADJ2fMMD4cDu3rpy6jHtVEJ8aRIazfD636ySBTU5kc= cosign
