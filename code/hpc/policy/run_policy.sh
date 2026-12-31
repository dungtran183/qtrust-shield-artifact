#!/bin/bash
set -u
R=$1; W=${W:-8}; O=$R/results; Q=$R/bin/qsim; mkdir -p "$O"; fail=0
cd "$R" || exit 1; T=data/test
if [ ! -s $T.txt ]; then
  bzcat "$R/data/eth-tx-10100000-10199999.txt.bz2" | "$R/bin/trace" -out "$T" || exit 1
fi
cat $T.txt | tee "$O/trace.txt"
A="-tv 38.6 -sv 117.0 -guard 1 -workers $W -trace $T -nets nets -first 1101 -resume"
sim() { local n=$1; shift
  if [ -s "$O/$n.jsonl" ] && [ -n "$(tail -c1 "$O/$n.jsonl")" ]; then sed -i.bak '$d' "$O/$n.jsonl"; fi
  echo "[$(date '+%F %T')] start $n"; "$Q" -exp "$n" "$@" $A ${EXTRA:-} -out "$O/$n.jsonl"; local rc=$?; echo "[$(date '+%F %T')] end $n rc=$rc $(wc -l < "$O/$n.jsonl") runs"; [ $rc = 0 ] || fail=1; }
sim plmain -seeds 30 -rate "$(cat rate.txt)"
sim plhigh -seeds 30 -rate "$(cat rate_high.txt)"
sim plsustain -seeds 10
sim plscale -seeds 10 -rate "$(cat rate.txt)"
[ $fail = 0 ] && date > "$O/DONE"
exit $fail
