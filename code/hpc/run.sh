#!/bin/bash
set -u
here=$(cd "$(dirname "$0")" && pwd); out=$1; mkdir -p "$out"; W=${W:-8}
B=${BIN:-$here/bin}
if [ "${SMOKE:-0}" = 1 ]; then G16=1 G64=0 C4=1 C16=0 T4=0 DUR="-dur 20" MAX=2000000; else G16=30 G64=10 C4=30 C16=10 T4=20 DUR="" MAX=120000000; fi
fail=0
exec 3>&1
step(){ local n=$1; shift; echo "[$(date '+%F %T')] start $n" >&3; "$@"; local rc=$?; echo "[$(date '+%F %T')] end $n rc=$rc" >&3; [ $rc = 0 ] || fail=1; }
tv=$("$B/qsim" -measure); echo "verify_us=$tv" | tee "$out/env.txt"
{ date; uname -srm; lscpu 2>/dev/null | grep -E 'Model name|^CPU\(s\)'; echo "workers=$W"; (cd "$B" && sha256sum qsim mcheck 2>/dev/null); } >> "$out/env.txt"
sim(){ [ "$3" = 0 ] || step "$1" "$B/qsim" -exp "$1" -first "$2" -seeds "$3" -workers "$W" -tv "$tv" $DUR -out "$out/$1.jsonl"; }
sim gate16 101 $G16
sim commit4 101 $C4
sim timeout4 101 $T4
sim gate64 101 $G64
sim commit16 101 $C16
python3 "$here/summary.py" "$out" > "$out/SUMMARY.md" || fail=1
mc(){ step "mcheck $*" "$B/mcheck" "$@" -max $MAX -workers "$W" >> "$out/mcheck.jsonl" 2>> "$out/mcheck.err"; }
for v in nocarry timeout late; do step "mcheck $v" "$B/mcheck" -size 4,1 -views 3 -variant $v >> "$out/mcheck.jsonl" 2>> "$out/mcheck.err"; done
mc -size 4,1 -views 3 -variant full
mc -size 4,1 -views 4 -variant full
mc -size 7,2 -views 2 -variant full
if [ "${SMOKE:-0}" != 1 ]; then
  mc -size 7,2 -views 3 -variant full
  mc -size 8,2 -views 3 -variant full
  mc -size 10,3 -views 2 -variant full
  mc -size 10,3 -views 3 -variant full
  mc -size 7,2 -views 4 -variant full
fi
python3 "$here/summary.py" "$out" > "$out/SUMMARY.md" || fail=1
echo "finished fail=$fail"; echo "fail=$fail $(date)" > "$out/DONE"
exit $fail
