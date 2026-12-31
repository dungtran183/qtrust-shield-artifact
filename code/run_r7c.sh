#!/bin/bash
set -e
Q=$1; O=$2; mkdir -p "$O"
r() { "$Q" -exp "$1" -first 701 -seeds "$2" -tv 38.6 -sv 117.0 -workers "$W" -guard 1 "${@:3}" -out "$O/$1.part" && mv "$O/$1.part" "$O/$1.jsonl"; }
W=$3
r rotahostile 60
r rotaonset 30
r rotabenign 30
r rotaprice 20 -drain 900
r rotaslow 20
r rotagate16 30
r rotagate64 10
date > "$O/DONE"
