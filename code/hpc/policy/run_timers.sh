#!/bin/bash
set -u
R=$1; TOOLS=$2; W=${W:-6}; O=$R/results; Q=$R/bin/qsim; fail=0
cd "$R" || exit 1
C="-tv 38.6 -sv 117.0 -guard 1 -workers $W -resume"; T="-timers x4"
WA="-trace data/test -nets nets -first 1301 -winoff 113205 -seeds 30"; WB="-trace data/test -nets nets -first 1331 -winoff 339615 -seeds 30"
sim() { local n=$1; shift
  if [ -s "$O/$n.jsonl" ] && [ -n "$(tail -c1 "$O/$n.jsonl")" ]; then sed -i.bak '$d' "$O/$n.jsonl"; fi
  echo "[$(date '+%F %T')] start $n"; "$Q" "$@" $C -out "$O/$n.jsonl"; local rc=$?; echo "[$(date '+%F %T')] end $n rc=$rc $(wc -l < "$O/$n.jsonl") runs"; [ $rc = 0 ] || fail=1; }
list() { local sfx=$1 a=$2 b=$3 f=$4 x s; shift 4; for s in $(seq $a $b); do for f_ in $f; do for x in "$@"; do echo "k4/$f_/$x$sfx $s"; done; done; done; }
M="idle learned/ideal learned/drain idle/resubmit learned/resubmit"
list /x4 1301 1330 "F0 F0.1" $M clpa/ideal clpa/drain learned/refuse poisoned/drain > "$O/main_a.pick"
list /x4 1331 1360 "F0 F0.1" $M > "$O/main_b.pick"
list "" 1301 1330 "F0 F0.1" idle learned/drain > "$O/old_a.pick"; list "" 1331 1360 "F0 F0.1" idle learned/drain > "$O/old_b.pick"
list /x4 1301 1330 F0.1 idle learned/drain > "$O/high.pick"
declare -a RUN; add() { RUN+=("$*"); }
add attack -exp lockgate -first 9201 -seeds 10 $T
add gate16 -exp measgate16 -first 1301 -seeds 30 $T
add gate64 -exp measgate64 -first 1301 -seeds 5 $T
for x in "" _old; do t=$T; s=/x4; [ -n "$x" ] && t="" && s=""
  add slow$x -exp capslow -only x20/F0.1/allcap$s -first 1301 -seeds 30 $t
  add hostile$x -exp caphostile -only switch/x10/allcap$s -first 1301 -seeds 30 $t
  for y in step10 step10-noepoch; do add step$x -exp measstep -only $y/F0.1/all$s -first 1301 -seeds 30 $t; done
done
add main_a -exp plmain -rate 10.5 $WA $T -pick "$O/main_a.pick"
add main_b -exp plmain -rate 10.5 $WB $T -pick "$O/main_b.pick"
add old_a -exp plmain -rate 10.5 $WA -pick "$O/old_a.pick"
add old_b -exp plmain -rate 10.5 $WB -pick "$O/old_b.pick"
add high -exp plhigh -rate 17.5 $WA $T -pick "$O/high.pick"
[ "${DRY:-}" ] && { printf '%s\n' "${RUN[@]}"; exit; }
IFS_=$IFS
for l in "${RUN[@]}"; do IFS=$IFS_; set -- $l; sim "$@"; done
for l in "${RUN[@]}"; do IFS=$IFS_; set -- $l; n=$1; case $n in *_old|old_*) continue;; esac; shift
  python3 "$TOOLS/timers.py" --open "$O/$n.jsonl" > "$O/$n.open" || { fail=1; continue; }
  [ -s "$O/$n.open" ] && { a="$*"; a=${a% -pick *}; sim ${n}_7200 $a -pick "$O/$n.open" -drain 7200; }
done
[ $fail = 0 ] && date > "$O/DONE"
exit $fail
