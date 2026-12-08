#!/usr/bin/env bash
set -euo pipefail
# Run in a disposable clone pinned by PUBLIC_CORPUS_MANIFEST.json.
# Use an independently verified candidate binary built at the manifest SHA.
bin=${GARUDA_BIN:?absolute candidate binary required}
repo=${1:?frozen checkout required}
out=${2:?fresh output directory required}
mkdir "$out"
for i in 1 2 3; do
  "$bin" analyze "$repo" --target linux/amd64 --cgo=false --json -o "$out/graph_$i.json"
done
