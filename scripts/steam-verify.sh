#!/bin/bash
set -euo pipefail
/usr/bin/shasum -a 256 -c - <<'HASH'
ab87de2a2396edc31e24d102eb54eca6a246eb38b7af5b3ce6c259c3de8fe317  dist/i386-windows/lsteamclient.dll
f9b837d110ccee3f21bf5ee44b9817c00ddbf48f30cb5eb8e86b8874cb4cdbb1  dist/x86_64-unix/lsteamclient.so
5eaac6231fb9c3d8089f32615118a2842bed3012979faee053ccc62a9460aaaf  dist/x86_64-windows/lsteamclient.dll
HASH
