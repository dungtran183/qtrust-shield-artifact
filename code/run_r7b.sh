#!/bin/bash
set -e
Q=$1; O=$2; T=(-tv 38.6 -sv 117.0 -workers "$3"); mkdir -p "$O"
"$Q" -exp guard -first 601 -seeds 30 "${T[@]}" -guard 1 -out "$O/guard.jsonl"
for g in 2 3; do for n in benign/any/on/F0.1 hostile/switch/on/F0.1; do
  "$Q" -exp guard -first 601 -seeds 30 "${T[@]}" -guard $g -only $n -out "$O/sens$g.jsonl"
done; done
"$Q" -exp onset -first 601 -seeds 30 "${T[@]}" -guard 1 -out "$O/onset.jsonl"
"$Q" -exp r7price -first 601 -seeds 20 "${T[@]}" -guard 1 -drain 900 -out "$O/r7price.jsonl"
"$Q" -exp guardgate16 -first 601 -seeds 30 "${T[@]}" -guard 1 -drain 900 -out "$O/guardgate16.jsonl"
"$Q" -exp guardgate64 -first 601 -seeds 10 "${T[@]}" -guard 1 -drain 900 -out "$O/guardgate64.jsonl"
date > "$O/DONE"
