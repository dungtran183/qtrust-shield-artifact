#!/bin/bash
set -e
Q=$1; O=$2; T=(-tv 38.6 -sv 117.0 -workers "$3" -guard 2); P=${4:-all}
if [ "$P" != 2 ]; then
  "$Q" -exp onset -first 501 -seeds 30 "${T[@]}" -out "$O/onset.jsonl"
  "$Q" -exp guardgate16 -first 501 -seeds 30 "${T[@]}" -out "$O/guardgate16.jsonl"
  "$Q" -exp r7price -first 501 -seeds 20 "${T[@]}" -out "$O/r7price.jsonl"
  date > "$O/DONE1"
fi
if [ "$P" != 1 ]; then
  "$Q" -exp guard -first 501 -seeds 30 "${T[@]}" -out "$O/guard.jsonl"
  for g in 1 3; do for n in benign/any/on/F0.1 hostile/switch/on/F0.1; do
    "$Q" -exp guard -first 501 -seeds 30 "${T[@]}" -guard $g -only $n -out "$O/sens$g.jsonl"
  done; done
  "$Q" -exp guardgate64 -first 501 -seeds 10 "${T[@]}" -out "$O/guardgate64.jsonl"
  date > "$O/DONE2"
fi
