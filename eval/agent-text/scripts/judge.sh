#!/usr/bin/env bash
# judge.sh LABEL TASK PATCH OUT: blinded grading of one patch by a separate
# model, with no tools, in an empty folder with a fresh HOME.
set -euo pipefail
label=$1 task=$2
patch=$(realpath "$3") out=$(realpath -m "$4")
here=$(cd "$(dirname "$0")/.." && pwd)
model=${EVAL_JUDGE_MODEL:-claude-opus-5-5}
d=$(mktemp -d)
mkdir -p "$d/home" "$d/cwd"
prompt="$(cat "$here/judge.md")

## Task

$(cat "$here/tasks/$task.md")

## Change ($label)

\`\`\`diff
$(cat "$patch")
\`\`\`"
cd "$d/cwd"
env -i PATH="$PATH" HOME="$d/home" ANTHROPIC_BASE_URL="${ANTHROPIC_BASE_URL:-}" \
  HTTPS_PROXY="${HTTPS_PROXY:-}" HTTP_PROXY="${HTTP_PROXY:-}" NO_PROXY="${NO_PROXY:-}" \
  NODE_EXTRA_CA_CERTS="${NODE_EXTRA_CA_CERTS:-}" SSL_CERT_FILE="${SSL_CERT_FILE:-}" \
  claude -p --model "$model" --tools "" --disable-slash-commands --strict-mcp-config \
    --no-session-persistence --output-format json <<<"$prompt" >"$out.raw"
python3 -c '
import json,re,sys
r=json.load(open(sys.argv[1]))["result"]
m=re.search(r"\{.*\}",r,re.S)
json.dump(json.loads(m.group(0)),open(sys.argv[2],"w"))' "$out.raw" "$out"
rm -rf "$d"
cat "$out"
