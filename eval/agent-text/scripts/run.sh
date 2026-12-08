#!/usr/bin/env bash
# run.sh CONDITION TASK: one fresh, isolated headless Claude Code run.
# Prints the run's random id. The condition and task of each id are kept in
# $EVAL_PRIVATE/mapping.tsv, which graders never see.
set -euo pipefail
cond=$1 task=$2
here=$(cd "$(dirname "$0")/.." && pwd)
: "${EVAL_BASE_REPO:?path of a flamconf clone}" "${EVAL_BASE_SHA:?commit the runs start from}"
: "${EVAL_RUNS:?folder for runs}" "${EVAL_PRIVATE:?folder for the id mapping}"
model=${EVAL_WORKER_MODEL:-claude-sonnet-5-5}
id=$(od -An -N6 -tx1 /dev/urandom | tr -d ' \n')
run=$EVAL_RUNS/$id
mkdir -p "$run/home" "$EVAL_PRIVATE"
printf '%s\t%s\t%s\t%s\n' "$id" "$cond" "$task" "$(date -u +%FT%TZ)" >>"$EVAL_PRIVATE/mapping.tsv"

# A clean repo whose only difference between conditions is CLAUDE.md.
# EVAL_BASE_REPO holds only the base history (no eval branch to peek at).
git clone -q --no-hardlinks --single-branch --no-tags "$EVAL_BASE_REPO" "$run/repo"
cd "$run/repo"
git checkout -q --detach "$EVAL_BASE_SHA"
git remote remove origin
cp "$here/conditions/$cond.md" CLAUDE.md
export GIT_AUTHOR_NAME=eval GIT_AUTHOR_EMAIL=eval@example.com GIT_COMMITTER_NAME=eval GIT_COMMITTER_EMAIL=eval@example.com
export GIT_AUTHOR_DATE=2026-12-01T00:00:00Z GIT_COMMITTER_DATE=2026-12-01T00:00:00Z
git -c commit.gpgsign=false commit -q --allow-empty -am "base"
git checkout -q -B main
git rev-parse HEAD >"$run/base-sha"
git branch -D -q "$(git for-each-ref --format='%(refname:short)' refs/heads | grep -v '^main$')" 2>/dev/null || true

# Fresh HOME (no user settings, memory, skills or CLAUDE.md), a minimal
# environment, and the same tool permissions for every condition.
tools='Read,Edit,Write,Glob,Grep,TodoWrite'
for c in go gofmt git ls cat head tail grep find sed awk wc mkdir diff cp mv rm chmod touch echo pwd sort printf test; do
  tools+=",Bash($c *),Bash($c)"
done
set +e
timeout "${EVAL_TIMEOUT:-2700}" env -i \
  PATH="$PATH" HOME="$run/home" \
  GOPATH="${GOPATH:-/root/go}" GOCACHE="${GOCACHE:-/root/.cache/go-build}" GOFLAGS= \
  ANTHROPIC_BASE_URL="${ANTHROPIC_BASE_URL:-}" \
  HTTPS_PROXY="${HTTPS_PROXY:-}" HTTP_PROXY="${HTTP_PROXY:-}" NO_PROXY="${NO_PROXY:-}" \
  NODE_EXTRA_CA_CERTS="${NODE_EXTRA_CA_CERTS:-}" SSL_CERT_FILE="${SSL_CERT_FILE:-}" \
  GIT_AUTHOR_NAME=dev GIT_AUTHOR_EMAIL=dev@example.com GIT_COMMITTER_NAME=dev GIT_COMMITTER_EMAIL=dev@example.com \
  claude -p "$(cat "$here/tasks/$task.md")" \
    --model "$model" \
    --permission-mode acceptEdits --allowedTools "$tools" \
    --disable-slash-commands --strict-mcp-config --no-chrome \
    --no-session-persistence --max-budget-usd "${EVAL_BUDGET:-12}" \
    --output-format stream-json --verbose \
    >"$run/transcript.jsonl" 2>"$run/stderr.txt"
echo $? >"$run/exit-code"
echo "$id"
