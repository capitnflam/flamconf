#!/usr/bin/env bash
export EVAL_RUNS=/tmp/claude-0/evalruns EVAL_PRIVATE=/tmp/claude-0/eval-private
cut -f1,3 $EVAL_PRIVATE/mapping.tsv | xargs -P 3 -L 1 bash -c '/tmp/claude-0/eval/harness/scripts/grade.sh "$0" "$1" > /tmp/claude-0/evalruns/$0/grade.log 2>&1; echo graded $0'
