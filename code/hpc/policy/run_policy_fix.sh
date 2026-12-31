#!/bin/bash
set -u
R=$1; TOOLS=$2; W=${W:-5}; O=$R/results; Q=$R/bin/qsim; fail=0
cd "$R" || exit 1
C="-tv 38.6 -sv 117.0 -guard 1 -workers $W -resume"
A="-trace data/test -nets nets -first 1201 -winoff 226410"
sim() { local n=$1; shift
  if [ -s "$O/$n.jsonl" ] && [ -n "$(tail -c1 "$O/$n.jsonl")" ]; then sed -i.bak '$d' "$O/$n.jsonl"; fi
  echo "[$(date '+%F %T')] start $n"; "$Q" "$@" $C -out "$O/$n.jsonl"; local rc=$?; echo "[$(date '+%F %T')] end $n rc=$rc $(wc -l < "$O/$n.jsonl") runs"; [ $rc = 0 ] || fail=1; }
main="-exp plfix -seeds 30 -rate $(cat rate.txt)"; high="-exp plhigh -seeds 30 -rate $(cat rate_high.txt)"
sus="-exp plsustain -seeds 10"; scale="-exp plscale -seeds 10 -rate $(cat rate.txt)"
sim lockgate -exp lockgate -first 9101 -seeds 10
sim plmain $main $A
sim plhigh $high $A
sim plsustain $sus $A
sim plscale $scale $A
for e in plmain:"$main" plhigh:"$high" plsustain:"$sus" plscale:"$scale"; do
  n=${e%%:*}; python3 "$TOOLS/policy_fix.py" --open "$O/$n.jsonl" > "$O/$n.open" || { fail=1; continue; }
  [ -s "$O/$n.open" ] && sim ${n}_7200 ${e#*:} $A -pick "$O/$n.open" -drain 7200
done
[ $fail = 0 ] && date > "$O/DONE"
exit $fail
