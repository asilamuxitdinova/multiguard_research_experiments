#!/usr/bin/env bash
# Copies the scripts from the server into scripts/. Needs a "kronk" entry in ~/.ssh/config.
set -euo pipefail
cd "$(dirname "$0")"

rsync -av kronk:'~/go-json-tuner/*.py' scripts/
rsync -av kronk:'~/go-json-tuner/evalgo/main.go' kronk:'~/go-json-tuner/evalgo/go.mod' kronk:'~/go-json-tuner/evalgo/go.sum' scripts/evalgo/
