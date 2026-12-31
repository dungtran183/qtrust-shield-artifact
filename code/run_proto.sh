#!/bin/bash
Q=$1; O=$2
lane() {
  local L=$1; shift
  local C=(-out "$O" -dur 25 -drain 15 -base $((21000 + L * 200)))
  for s in "$@"; do
    "$Q" "${C[@]}" -seed $s -name pbft-n4 -n 4 -proto 0
    "$Q" "${C[@]}" -seed $s -name jolteon-n4 -n 4 -proto 1
    "$Q" "${C[@]}" -seed $s -name pbft-n7 -n 7 -proto 0
    "$Q" "${C[@]}" -seed $s -name jolteon-n7 -n 7 -proto 1
    "$Q" "${C[@]}" -seed $s -name switch-n7 -n 7 -sw 5
    for sh in full filter none; do
      "$Q" "${C[@]}" -seed $s -name hostile-$sh-n7 -n 7 -F 0.15 -byz push -sw 5 -weak -mig 4 -hotmig -shield $sh
    done
  done
}
for i in 0 1 2 3 4; do lane $i $((301 + 2 * i)) $((302 + 2 * i)) & done
wait
