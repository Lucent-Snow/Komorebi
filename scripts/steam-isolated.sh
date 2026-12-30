#!/bin/bash
set -euo pipefail
umask 077
here=$(cd "$(dirname "$0")" && pwd -P)
cd "$here"
exec /usr/bin/env -i HOME="$here/home" SDKROOT="/Library/Developer/CommandLineTools/SDKs/MacOSX.sdk" PATH="/Library/Developer/CommandLineTools/usr/bin:/usr/bin:/bin:/usr/sbin:/sbin:$here/llvm/bin" TMPDIR="$here/tmp/" XDG_CACHE_HOME="$here/home/cache" CLANG_MODULE_CACHE_PATH="$here/home/clang" LC_ALL=C LANG=C MACOSX_DEPLOYMENT_TARGET=15.0 /usr/bin/nice -n 16 /usr/bin/sandbox-exec -f "$here/build.sb" "$@"
