#!/bin/bash
# Reports are data. Only a clean source checkout gets a publishable revision.
set -euo pipefail
cd "$(dirname "$0")/.."
if git rev-parse --verify HEAD >/dev/null 2>&1 &&
   [[ -z "$(git status --porcelain --untracked-files=all -- . ':(exclude)compat/reports/**')" ]]; then
  git rev-parse --verify HEAD
else
  printf '%s\n' local
fi
