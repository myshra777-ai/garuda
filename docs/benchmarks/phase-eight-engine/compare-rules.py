"""Compare every in-scope reported call edge to independently parsed source locations."""
from collections import Counter, defaultdict
from functools import cache
import json
from pathlib import Path
import re
import sys

bundle = Path(__file__).resolve().parent
if len(sys.argv) != 4 or sys.argv[1] not in {"openmeter", "polar"}:
    raise SystemExit("usage: compare-rules.py [openmeter|polar] CHECKOUT GRAPH")
repo = sys.argv[1]
checkout = Path(sys.argv[2]).resolve()
graph = Path(sys.argv[3]).resolve()
oracle = bundle / f"{repo}-labels.json"
excluded = re.compile(r"(^|/)(tests?|testutils?|testhelpers?|testing|testsupport|test-utils?|__mocks__|mocks?|integration-tests?|e2e|examples?|testdata)(/|$)|(^|/)test_|fixture", re.I)

def objects(path, array):
    """Read objects in the pretty-printed top-level arrays emitted by analyze."""
    header = f'  "{array}": [\n'
    with path.open() as stream:
        for line in stream:
            if line == header:
                break
        else:
            raise ValueError(f"Graph lacks {array}")
        buffer = []
        for line in stream:
            if line in ("  ],\n", "  ]\n"):
                return
            buffer.append(line)
            if line in ("    },\n", "    }\n"):
                yield json.loads("".join(buffer).rstrip().removesuffix(","))
                buffer.clear()
        raise ValueError("Truncated graph JSON")

def relative(path):
    source = Path(path)
    if not source.is_absolute():
        return path
    canonical = source.resolve()
    return str(canonical.relative_to(checkout)) if canonical.is_relative_to(checkout) else path

labels = [r for r in json.loads(oracle.read_text()) if not excluded.search(r["file"])]
if repo == "polar":
    labels = json.loads(oracle.read_text())
by_site = defaultdict(list)
for index, record in enumerate(labels):
    for line in record["lines"]:
        by_site[(record["rule"], record["file"], line)].append(index)

@cache
def generated_source(path):
    candidate = (checkout/path).resolve()
    if not candidate.is_relative_to(checkout) or not candidate.is_file() or candidate.suffix != ".go":
        return False
    with candidate.open() as stream:
        for line in stream:
            if re.fullmatch(r"// Code generated .* DO NOT EDIT\.\s*", line):
                return True
            if line.startswith("package "):
                break
    return False

names = {entity["id"]: entity["name"] for entity in objects(graph, "entities")} if repo == "polar" else {}
targets_go = {"context.Background": "context", "context.TODO": "context",
              "builtin.panic": "panic", "log/slog.Default": "slog.Default"}
matched = defaultdict(list)
extra = []
for edge in objects(graph, "relationships"):
    if edge["type"] not in {"CALLS", "REFERENCES"}:
        continue
    target = edge["to"]
    if repo == "openmeter":
        rule = targets_go.get(target)
    else:
        rule = "session.commit" if re.search(r"(?:^|[.*])(?:AsyncSession|session)\.commit$", target) else None
    if not rule:
        continue
    source = edge.get("evidence", {})
    path = relative(source.get("file", ""))
    if not path or excluded.search(path) or generated_source(path):
        continue
    if repo == "polar" and not path.startswith(("server/polar/", "server/scripts/")):
        continue
    line = source.get("line_start", source.get("line", 0))
    symbol = names.get(edge["from"], edge["from"])
    observed = dict(rule=rule, file=path, line=line, symbol=symbol, target=target, edge_type=edge["type"])
    candidates = [i for i in by_site[(rule, path, line)] if re.search(
        rf"(?:^|[.:]){re.escape(labels[i]['symbol'])}(?:@[^#]+#\d+)?$", symbol)]
    if candidates:
        for index in candidates:
            matched[index].append(observed)
    else:
        extra.append(observed)

summary = {"repo": repo, "ground_truth": dict(Counter(row["rule"] for row in labels)),
           "exact": dict(Counter(labels[index]["rule"] for index in matched)),
           "unmatched_labels": [row for i, row in enumerate(labels) if i not in matched],
           "unmatched_edges": extra,
           "matches": [{"ground_truth": labels[index], "evidence": findings} for index, findings in matched.items()]}
print(json.dumps(summary, indent=2))
