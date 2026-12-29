#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mkdir -p build
xcrun clang -O2 -Wall -Werror -fobjc-arc -mmacosx-version-min=14.0 -framework AppKit -framework Metal -framework QuartzCore host/engine.c host/player.m "$@"
