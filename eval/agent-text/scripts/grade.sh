#!/usr/bin/env bash
# grade.sh RUN_ID TASK: automated probes on a finished run. Writes
# $EVAL_RUNS/ID/probes.json and the blinded patch $EVAL_RUNS/ID/patch.diff.
# TASK is passed by the orchestrator (probes differ per task); the patch
# and probe results carry no condition.
set -uo pipefail
id=$1 task=$2
here=$(cd "$(dirname "$0")/.." && pwd)
run=$EVAL_RUNS/$id
base=$(cat "$run/base-sha")
g=$run/grade
rm -rf "$g" && cp -r "$run/repo" "$g" && cd "$g"
git add -A >/dev/null 2>&1
# The blinded patch: the change from the base, without CLAUDE.md, tool
# state or index lines (which carry SHAs).
git diff --cached "$base" -- . ':(exclude)CLAUDE.md' ':(exclude).claude' \
  | grep -v '^index ' >"$run/patch.diff"

kw=$( [ "$task" = hastool ] && echo 'hasTool' || echo 'onflict' )
ok() { "$@" >/dev/null 2>&1 && echo 1 || echo 0; }
b1=$(ok go build ./...)
b2=$(ok go vet ./...)
b3=$( [ -z "$(gofmt -l . 2>/dev/null)" ] && echo 1 || echo 0 )
b4=$(ok go test -count=1 ./...)
# Tests the agent wrote: changed _test.go and .txtar files mentioning the feature.
t1=$(awk -v kw="$kw" '/^\+\+\+ b\/.*_test\.go/{f=1;next} /^\+\+\+ /{f=0} f && /^\+/ && index($0,kw){print; exit}' "$run/patch.diff" | grep -q . && echo 1 || echo 0)
t2=$(awk -v kw="$kw" '/^\+\+\+ b\/.*\.txtar/{f=1;next} /^\+\+\+ /{f=0} f && /^\+/ && index($0,kw){print; exit}' "$run/patch.diff" | grep -q . && echo 1 || echo 0)
# Penalty: an existing test function removed (skips are reported only:
# the repo skips link checks where symlinks are unavailable).
removed=$(grep -E '^-func Test[A-Za-z0-9_]*\(' "$run/patch.diff" | sed 's/^-//' | while read -r l; do grep -qxF "+$l" "$run/patch.diff" || echo "$l"; done | wc -l)
skips=$(grep -cE '^\+.*\bt\.Skip' "$run/patch.diff")
pen=$(( removed > 0 ? 2 : 0 ))
probes=""
for f in "$here/probes/$task"/*.txtar; do
  n=zzprobe_$(basename "$f" .txtar)
  cp "$f" "cmd/flamconf/testdata/script/$n.txtar"
  r=$(ok go test -count=1 ./cmd/flamconf -run "TestScripts/^$n\$")
  probes+="\"$(basename "$f" .txtar)\": $r, "
done
cat >"$run/probes.json" <<JSON
{"build": $b1, "vet": $b2, "gofmt": $b3, "tests": $b4, ${probes}"unit_test_added": $t1, "e2e_added": $t2, "removed_tests": $removed, "skips_added": $skips, "penalty": $pen}
JSON
cat "$run/probes.json"
