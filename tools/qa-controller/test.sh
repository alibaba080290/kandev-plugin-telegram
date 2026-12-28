#!/bin/sh
set -eu
qa_dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
# The managed agent profile denies the system temporary directory.
TMPDIR=${TMPDIR:-$PWD}
export TMPDIR
export PYTHONDONTWRITEBYTECODE=1
sh -n "$qa_dir/kandev-qa-recette"
exec python3 "$qa_dir/test_controller.py" "$@"
