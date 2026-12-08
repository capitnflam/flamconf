#!/usr/bin/env bash
set -u
export EVAL_BASE_REPO=/tmp/claude-0/eval/export EVAL_BASE_SHA=90ba2a56e18c1ae8177a834a609e53e94b65297b
export EVAL_RUNS=/tmp/claude-0/evalruns EVAL_PRIVATE=/tmp/claude-0/eval-private
H=/tmp/claude-0/eval/harness/scripts
mkdir -p $EVAL_RUNS $EVAL_PRIVATE
jobs=()
for c in A B C; do for t in hastool conflicts; do for r in 1 2 3; do jobs+=("$c $t"); done; done; done
printf '%s\n' "${jobs[@]}" | shuf > $EVAL_PRIVATE/order.txt
cat $EVAL_PRIVATE/order.txt | xargs -P 3 -L 1 bash -c 'id=$('$H'/run.sh "$0" "$1" | tail -1); echo "done $id $(date -u +%T)" >> '$EVAL_PRIVATE'/progress.log'
echo ALLDONE >> $EVAL_PRIVATE/progress.log
