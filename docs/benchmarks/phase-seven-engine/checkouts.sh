#!/usr/bin/env bash
set -euo pipefail
bundle=$(cd -- "$(dirname -- "$0")" && pwd)
destination=${1:?fresh corpus directory required}
mkdir "$destination"
python3 - "$bundle/corpus.json" <<'PY' | while IFS=$'\t' read -r name url sha; do
import json, sys
for repo in json.load(open(sys.argv[1]))["corpus"]:
    print(repo["name"], repo["url"], repo["commit"], sep="\t")
PY
    mkdir "$destination/$name"
    git -C "$destination/$name" init -q
    git -C "$destination/$name" remote add origin "$url"
    git -C "$destination/$name" fetch --depth=1 origin "$sha"
    git -C "$destination/$name" checkout -q --detach FETCH_HEAD
    test "$(git -C "$destination/$name" rev-parse HEAD)" = "$sha"
done
