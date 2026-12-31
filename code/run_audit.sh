#!/bin/sh
set -e
Q=$1; O=$2; W=$3
r() { e=$1; n=$2; shift 2; "$Q" -exp "$e" -first 301 -seeds "$n" -tv 38.6 -sv 117.0 -workers "$W" "$@"; }
for x in "live 10" "comp4 30" "r2 30" "r5 30" "controls 30" "learn 20" "r4 20" "gate16 30" "gate64 10" "over16 10" "over4 30" "scope16 30" "scope64 10" "xto 20"; do
  set -- $x; r "$1" "$2" -out "$O/$1.jsonl"
done
r drain 30 -out "$O/drain.jsonl"
r drain 30 -only epochs/m5/drain/F0.1 -drain 900 -out "$O/drain900.jsonl"
date > "$O/DONE"
