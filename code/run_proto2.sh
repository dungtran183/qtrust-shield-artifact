#!/bin/bash
Q=$1; O=$2; T=(-dur 35 -drain 40); H=(-F 0.15 -byz push -sw 5 -weak -mig 4 -hotmig)
lane() {
  local B=$((21000 + $1 * 200)); shift
  for s in "$@"; do
    R=("$Q" -out "$O/proto.jsonl" "${T[@]}" -base $B -seed $s)
    "${R[@]}" -name pbft-n4 -n 4 -proto 0
    "${R[@]}" -name jolteon-n4 -n 4 -proto 1
    "${R[@]}" -name pbft-n7 -n 7 -proto 0
    "${R[@]}" -name jolteon-n7 -n 7 -proto 1
    "${R[@]}" -name switch-n7 -n 7 -sw 5
    for sh in full filter none; do "${R[@]}" -name hostile-$sh-n7 -n 7 "${H[@]}" -shield $sh; done
  done
}
big() { local B=$1; shift; for s in 301 302 303 304 305; do "$Q" -out "$O/proto16.jsonl" "${T[@]}" -base $B -n 16 -seed $s "$@"; done; }
for i in 0 1 2 3 4; do lane $i $((301 + 2 * i)) $((302 + 2 * i)) & done
wait
(big 21000 -name pbft-n16 -proto 0; big 21000 -name hostile-full-n16 "${H[@]}") &
(big 21200 -name jolteon-n16 -proto 1; big 21200 -name hostile-filter-n16 "${H[@]}" -shield filter) &
wait
date > "$O/DONE_PROTO"
