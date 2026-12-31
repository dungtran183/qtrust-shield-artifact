#!/bin/bash
Q=$1; O=$2
lane() {
  local B=$1; shift
  for s in 301 302 303 304 305; do "$Q" -out "$O" -dur 25 -drain 15 -base $B -n 16 -seed $s "$@"; done
}
(lane 21000 -name pbft-n16 -proto 0; lane 21000 -name hostile-full-n16 -F 0.15 -byz push -sw 5 -weak -mig 4 -hotmig) &
(lane 21200 -name jolteon-n16 -proto 1; lane 21200 -name hostile-filter-n16 -F 0.15 -byz push -sw 5 -weak -mig 4 -hotmig -shield filter) &
wait
