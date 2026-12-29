#!/bin/bash
# Optional dependency setup. Fetches the single pinned public release, never a game.
set -euo pipefail
cd "$(dirname "$0")/.."
dest=build/deps
mkdir -p "$dest"
asset=shinki-emu-core-art3m1s-core-branch-master-6f8a4bab9d414f21a738a49cc83718e26ab3c66d3b658110adf1fd9e19c36346-macos-aarch64.zip
curl -fLSs --retry 2 "https://github.com/Project-Shinkirou/art3m1s-core/releases/download/snapshot-eead53799b3a-shinki-17/$asset" -o "$dest/core17.zip"
echo "9e78e86a082c166955d379fcee0c825325579f30ec544b77d5480c392af8389e  $dest/core17.zip" | shasum -a 256 --check
ditto -x -k "$dest/core17.zip" "$dest/core17"
