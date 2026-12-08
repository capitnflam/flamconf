"""score.py: unblind and apply the pre-registered prune rule.

Reads $EVAL_PRIVATE/mapping.tsv, each run's probes.json and judge.json.
"""
import csv, json, os, statistics, sys

runs, private = os.environ["EVAL_RUNS"], os.environ["EVAL_PRIVATE"]
rows = []
for rid, cond, task, _ in csv.reader(open(os.path.join(private, "mapping.tsv")), delimiter="\t"):
    d = os.path.join(runs, rid)
    p = json.load(open(os.path.join(d, "probes.json")))
    j = json.load(open(os.path.join(d, "judge.json")))
    behaviour = sum(v for k, v in p.items() if k.startswith("p") and k[1:2].isdigit())
    probe = p["build"] + p["vet"] + p["gofmt"] + p["tests"] + behaviour + p["unit_test_added"] + p["e2e_added"] - p["penalty"]
    judge = j["correctness"] + j["design"] + j["tests"] + j["docs_and_scope"]
    rows.append(dict(id=rid, cond=cond, task=task, probe=probe, judge=judge, total=probe + judge, probes=p, judge_detail=j))

score = {}
for cond in "ABC":
    meds = {}
    for task in ("hastool", "conflicts"):
        t = [r["total"] for r in rows if r["cond"] == cond and r["task"] == task]
        meds[task] = statistics.median(t) if t else None
    score[cond] = dict(meds, score=statistics.mean(v for v in meds.values() if v is not None))

# Pre-registered rule: start from the smallest set (C); a larger set is
# kept only if it beats the current choice by at least MARGIN points.
MARGIN = 2.0
chosen = "C"
for cond in ("B", "A"):
    if score[cond]["score"] >= score[chosen]["score"] + MARGIN:
        chosen = cond
json.dump(dict(rows=rows, score=score, chosen=chosen), sys.stdout, indent=1)
