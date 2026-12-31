#!/bin/bash
set -e
Q=$1; O=$2; W=$3; mkdir -p "$O"
r() { "$Q" -exp "$1" -first 801 -seeds "$2" -tv 38.6 -sv 117.0 -workers "$W" -guard 1 -out "$O/$1.part" && mv "$O/$1.part" "$O/$1.jsonl"; date "+%T $1"; }
r measslow 30
r meashostile 30
r measstep 20
r measlate 20
r measrest 20
r measgate16 30
r measgate64 10
date > "$O/DONE"
