#!/bin/sh
Q=$1; O=$2; W=$3; set -e
"$Q" -exp composeatk -first 401 -seeds 30 -tv 38.6 -sv 117.0 -workers "$W" -out "$O/composeatk.jsonl"
"$Q" -exp cost4 -first 401 -seeds 30 -tv 38.6 -sv 117.0 -workers "$W" -out "$O/cost4.jsonl"
"$Q" -exp sustain -first 401 -seeds 20 -tv 38.6 -sv 117.0 -workers "$W" -out "$O/sustain.jsonl"
"$Q" -exp cost16 -first 401 -seeds 20 -tv 38.6 -sv 117.0 -workers "$W" -out "$O/cost16.jsonl"
"$Q" -exp compose -first 401 -seeds 30 -tv 38.6 -sv 117.0 -workers "$W" -out "$O/compose.jsonl"
"$Q" -exp mig -first 401 -seeds 30 -tv 38.6 -sv 117.0 -workers "$W" -out "$O/mig.jsonl"
date > "$O/DONE"
