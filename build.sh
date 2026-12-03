#!/bin/sh
# Builds the release directory: module.yaml, one binary per platform and a
# checksums.txt covering every file it lists. Install with:
#   prusa-connect module add <module path>@0.1.0 -from ./release [-approve]
set -eu

cd "$(dirname "$0")"
NAME=prusa-connect-shoutrrr
PLATFORM=linux_amd64

rm -rf release
mkdir -p release
cp module.yaml release/
cp README.md release/
go build -trimpath -o "release/${NAME}_${PLATFORM}" .
(
    cd release
    sha256sum module.yaml README.md "${NAME}_${PLATFORM}" > checksums.txt
    cat checksums.txt
)
echo "release/ is ready: ./release/${NAME}_${PLATFORM}"
