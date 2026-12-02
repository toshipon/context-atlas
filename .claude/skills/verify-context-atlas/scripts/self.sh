#!/usr/bin/env bash
# Context Atlas on its own repository (the one real project it may be shown): a clone of HEAD
# in the run, `atlas init --adapter git --ignore-fixtures`, index, explore, and the timings.
# Prints the project dir last.
source "$(dirname "$0")/lib.sh"; need_run
T=self; D="$VERIFY_RUN/projects/self"
rm -rf "$D"; git clone -q "$REPO" "$D"
rec $T "$ATLAS" init --adapter git --ignore-fixtures --dir "$D" --lang en
rec $T "$ATLAS" index --dir "$D" --lang en
rec $T "$ATLAS" status --dir "$D" --lang en
rec $T "$ATLAS" search "incremental update equals full rebuild" --limit 5 --dir "$D" --lang en
rec $T "$ATLAS" features --dir "$D" --lang en || true
rec $T "$ATLAS" explore --dir "$D" --lang en
echo "$D"
