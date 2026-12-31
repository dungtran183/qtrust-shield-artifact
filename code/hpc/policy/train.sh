#!/bin/bash
Q=$1; T=$2; N=$3
hi=$(sed 's/.*split block 10050000 at transaction //' "$T.txt")
one() { "$Q" -exp train -trace "$T" -trlo 0 -trhi "$hi" -iters 60 -rate 15 -seed0 "$2" $3 -netout "$N/$1$2.json" > "$N/$1$2.log"; }
for s in 1 2 3; do
  one learned $s "" & a=$!; one poisoned $s -poison & b=$!
  wait $a || exit 1; wait $b || exit 1
done
