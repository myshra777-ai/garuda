"""Normalize the graph using the exact repeatability comparator."""
import hashlib
import json
from pathlib import Path
import sys

volatile = {"generated_at", "generatedAt", "timestamp", "created_at", "started_at",
            "finished_at", "duration", "repo_path", "output_path", "analyzed_at"}

def normalized(value):
    if isinstance(value, dict):
        return {key: normalized(child) for key, child in value.items()
                if key not in volatile and not key.endswith("_ms")}
    if isinstance(value, list):
        return [normalized(child) for child in value]
    return value

for name in sys.argv[1:]:
    graph = json.loads(Path(name).read_text())
    digest = hashlib.sha256(json.dumps(normalized(graph), sort_keys=True).encode()).hexdigest()
    print(digest, name)
