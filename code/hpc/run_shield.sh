#!/bin/bash
set -u
here=$(cd "$(dirname "$0")" && pwd); out=$1; mkdir -p "$out"; W=${W:-8}; B=${BIN:-$here/bin}/qsim2
fail=0
exec 3>&1
read -r tv sv <<< "$("$B" -measure)"
{ echo "verify_us=$tv shield_ns=$sv"; date; uname -srm; lscpu 2>/dev/null | grep -E 'Model name|^CPU\(s\)'; echo "workers=$W"; (sha256sum "$B" 2>/dev/null || shasum -a 256 "$B") | cut -c1-64; } | tee "$out/env.txt"
sim(){ local n=$2 d=""; [ "${SMOKE:-0}" = 1 ] && { n=1; d="-dur 30"; }
  echo "[$(date '+%F %T')] start $1" >&3; "$B" -exp "$1" -first 301 -seeds "$n" -workers "$W" -tv "$tv" -sv "$sv" $d -out "$out/$1.jsonl" 2>> "$out/err.txt"; local rc=$?
  echo "[$(date '+%F %T')] end $1 rc=$rc" >&3; [ $rc = 0 ] || fail=1; python3 "$here/summary_shield.py" "$out" > "$out/SUMMARY.md" || fail=1; }
sim gate16 30; sim live 10; sim gate64 10; sim r2 30; sim r5 30; sim r4 20; sim comp4 30; sim over4 30; sim over16 10
echo "finished fail=$fail"; echo "fail=$fail $(date)" > "$out/DONE"; exit $fail
