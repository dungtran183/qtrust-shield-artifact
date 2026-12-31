#!/bin/bash
Q=$1; O=$2; T=(-n 7 -dur 35 -drain 40); C=(-F 0.15 -proto 1 -sw 5); D=(-F 0.15 -sw 5 -byz defy -r7 all)
lane() {
  local B=$((21000 + $1 * 200)); shift
  for s in "$@"; do
    R=("$Q" -out "$O/net.jsonl" -base $B -seed $s)
    "${R[@]}" "${T[@]}" -name idle -F 0.15
    "${R[@]}" "${T[@]}" -name switch-off "${C[@]}"
    "${R[@]}" "${T[@]}" -name switch-all "${C[@]}" -r7 all
    "${R[@]}" "${T[@]}" -name defy-all "${D[@]}"
    "${R[@]}" "${T[@]}" -name defy-filter "${D[@]}" -shield filter
    "${R[@]}" "${T[@]}" -name lag-all -F 0.08 -proto 1 -sw 5 -r7 all -lag 3
    "${R[@]}" "${T[@]}" -name jolteon-off -proto 1
    "${R[@]}" "${T[@]}" -name jolteon-all -proto 1 -r7 all
    if [ $s -le 905 ]; then
      for a in off fixed all; do "${R[@]}" -n 7 -dur 60 -drain 200 -slow 10 -rate 15 -F 0.15 -proto 1 -name slow-$a -r7 $a; done
    fi
  done
}
lane 0 901 905 909 & lane 1 902 906 910 & lane 2 903 907 & lane 3 904 908 &
wait
date > "$O/DONE"
