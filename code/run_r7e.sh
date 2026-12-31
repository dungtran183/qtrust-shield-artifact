#!/bin/bash
set -e
Q=$1; O=$2; W=$3; mkdir -p "$O"
r() { "$Q" -exp "$1" -first 1001 -seeds "$2" -tv 38.6 -sv 117.0 -workers "$W" -guard 1 -out "$O/$1.part" && mv "$O/$1.part" "$O/$1.jsonl"; date "+%T $1"; }
r capslow 30
r caphostile 30
r capload 20
r caplate 20
r capnormal 20
r capgate16 30
r capgate64 10
date > "$O/DONE"
