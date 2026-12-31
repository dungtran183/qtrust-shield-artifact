# Artifact of "QTrust: An Actuation Shield for Learned Controllers of Sharded BFT Ledgers"

Requirements: Go 1.19 or newer (standard library only), Python 3.9 or newer (standard library only).

The manuscript itself is not part of this repository. Every file is plain text (Markdown, JSON lines, YAML, Go, Python, shell).
`CLAIMS.md` tells when each claims file was written, what was known at that time, and where its results are.
In `code/archive`, `results/pilot1_522447` and `claims.yaml` is the pilot of 2026-12-27, which no number of the paper uses.

| Path | Content |
|---|---|
| `code/cmd/qsim` | message-level simulator (Section 5, supplement "Simulator") |
| `code/cmd/qnode` | networked prototype, one process per validator |
| `code/cmd/acheck`, `code/cmd/hcheck`, `code/cmd/mcheck` | explorers for Models M, H and C |
| `spec/shield_modelcheck.py`, `spec/redraw_budget.py` | Model A, draw budget |
| `claims_shield.yaml`, `claims_proto.yaml` | claims with criteria, written before the main and the prototype campaign |
| `results/shield1_522606` | logs of the main campaign (3,100 runs) |
| `results/controls_20261229` | logs of the runs added later (marked with a dagger in the paper) and of the prototype |
| `claims_revision.yaml`, `claims_revision_proto.yaml`, `claims_revision_mig.yaml`, `claims_revision_t2.yaml`, `claims_revision_r7.yaml`, `claims_revision_r7b.yaml`, `claims_revision_r7c.yaml`, `claims_revision_r7d.yaml`, `claims_revision_r7net.yaml`, `claims_revision_n16.yaml` | claims with margins for the revision of 2026-12-29, each written before its runs; `results/revision_20261229/claims.sha256` holds their hashes at that time |
| `results/revision_20261229` | logs of the paired cost comparison, the load sweep, the safe compositions, and the second prototype campaign (marked with a double dagger); `audit/` holds the archived runs repeated with counters for open outcomes, `cost4x.jsonl` the 120 new seeds for one row of the cost table, `r7/` and `r7b/` the first and the second campaign for rule R7 (phi = 2 and phi = 1; `code/run_r7.sh`, `code/run_r7b.sh`, `code/cmd/qsim/guard.go`; the paper reports both), `r7c/` the third campaign, with rotation timeouts, that the paper shows (`code/run_r7c.sh`, `code/cmd/qsim/fallback.go`), `r7d/` the fourth campaign, with measured delays (`code/run_r7d.sh`, `code/cmd/qsim/measured.go`), `r7net/` rule R7 in the networked prototype (`code/run_proto_r7.sh`, `code/cmd/qnode/r7.go`, about an hour; `diag905.jsonl` repeats the one run that ended with open transactions, with a longer drain), and `proto16solo.jsonl` the 32-validator prototype runs executed one at a time |
| `claims_revision_r7e.yaml`, `results/revision_20261229/r7e` | claims and logs of the fifth campaign on R7, with a block limit that follows the measured delay (`code/run_r7e.sh`, `code/cmd/qsim/cap.go`); `r7e_diag/` repeats the runs that ended with open transactions |
| `claims_revision_policy.yaml`, `results/policy` | first placement campaign (four of seven claims missed at least in part); `results/policy_diag` holds the diagnosis |
| `claims_revision_policy_fix.yaml`, `results/policy_fix` | second placement campaign, after the check of locked accounts was corrected (claim C3 missed with silent validators, C1 not fully confirmed); `results/policy_fix_diag` holds the diagnosis of both |
| `claims_revision_timers.yaml`, `results/timers` | third placement campaign, with one doubling of the commit timeout per four views; `claims.sha256` holds the hashes taken before the first run, `results/timers_pilot` the pilot runs of all variants |
| `code/hpc/policy` | scripts of the placement campaigns (`run_policy.sh`, `run_policy_fix.sh`, `run_timers.sh`), training (`train.sh`), and the trained networks (`nets/`) |
| `code/cmd/trace`, `code/third_party` | converter for the public Ethereum data (Zenodo, DOI 10.5281/zenodo.4718440, CC BY 4.0, not included here), licence of BlockEmulator, from which CLPA was ported |
| `results/shield_rules`, `results/revision_models` | output of the explorers and of the committee sampler |
| `code/hpc/run_shield.sh`, `code/hpc/run.sh` | scripts of the main campaign and of the pilot on the compute node |
| `gen/` | generated numbers, tables and plot data |
| `tools/numbers.py`, `tools/placement.py` | generate every number, table and plot of the evaluation from the logs; the second covers the placement campaigns, the commit timeouts and the block limit. `tools/policy.py`, `tools/policy_fix.py`, `tools/r7e.py` and `tools/timers.py` print the recorded claims |

## Quick check (a few minutes)
    cd code && go vet ./... && go test ./cmd/qsim ./cmd/qnode && go build -o qsim ./cmd/qsim && go build -o qnode ./cmd/qnode
    ./qsim -exp gate16 -first 301 -seeds 1 -tv 38.6 -sv 117        # one seed of every safety gate
    ./qnode -name demo -n 4 -F 0.13 -byz push -mig 4 -hotmig -shield none    # money appears: conserved = false
    ./qnode -name demo -n 4 -F 0.13 -byz push -mig 4 -hotmig -shield full    # conserved = true
    cd .. && python3 tools/numbers.py && python3 tools/placement.py    # rewrites gen/

## Full campaigns
    ./qsim -exp <e> -first 301 -seeds <s> -tv 38.6 -sv 117 -out <file>
| `-exp` | seeds | table or figure |
|---|---|---|
| gate16, gate64 | 30, 10 | removed and weakened rules |
| cost4, cost16, sustain | 30, 20, 20 (first seed 401) | idle cost with paired arrivals, sustainable rate |
| compose, composeatk | 30 (first seed 401) | safe compositions |
| draws | 200000 | committee sampler against the exact probability |
| over4, over16, load | 30, 10, 10 | first idle-cost comparison; its arms did not receive the same arrivals, and only the rows with a controller are still used |
| r2, r4, r5, controls, xto | 30, 20, 30, 30, 20 | price of the rules |
| comp4, live | 30, 10 | hostile controller |
| scope16, scope64 | 30, 10 | coverage and place of the check |
| learn, proto, drain | 20, 10, 30 | learned selector, counterpart of the prototype runs, lock-and-wait migration (`epochs/m5/drain/F0.1` with `-drain 900`) |

`code/run_revision.sh <qsim> <dir> <workers>` runs the campaign of the revision in about 40 minutes on 6 cores, `code/run_audit.sh` repeats the
archived simulations, and `code/run_proto2.sh <qnode> <dir>` runs the prototype campaign in about 35 minutes on 8 cores. `code/run_proto.sh`
and `code/run_proto16.sh` belong to the first prototype campaign, whose program had an error in its view synchronisation.
The program used for the second placement campaign added floating-point numbers in the order of a hash table, so runs of the poisoned policy could
differ between executions; 100 repeated runs of the learned policy did not. The sum now has a fixed order (`TestViewOrder`). Otherwise the simulator is deterministic: with the same `-tv` and `-sv` it reproduces every logged count, and all times up to floating-point rounding
(relative difference below 1e-13 between an ARM laptop and the x86 compute node). `wall_s` is the elapsed time and differs. The prototype uses real
time and TCP, so its latencies vary between runs.

## Usage of the scripts
| Script | Arguments |
|---|---|
| `code/run_revision.sh`, `code/run_audit.sh`, `code/run_r7b.sh`, `code/run_r7c.sh`, `code/run_r7d.sh`, `code/run_r7e.sh` | `<qsim binary> <output directory> <workers>` |
| `code/run_r7.sh` | `<qsim binary> <output directory> <workers> <part 1, 2 or all>` |
| `code/run_proto.sh`, `code/run_proto16.sh` | `<qnode binary> <output.jsonl>` |
| `code/run_proto2.sh`, `code/run_proto_r7.sh` | `<qnode binary> <output directory>` |
| `code/hpc/policy/train.sh` | `<qsim binary> <trace> <network directory>`; trains on blocks 10.00 to 10.05 million |
| `code/hpc/policy/run_policy.sh` | `ROOT`, which holds `bin/`, `nets/`, `data/`, `rate.txt`, `rate_high.txt`; `W` sets the workers |
| `code/hpc/policy/run_policy_fix.sh`, `code/hpc/policy/run_timers.sh` | `ROOT TOOLS`, with `TOOLS` the folder `tools/` |

## Differences from the files used in the campaigns
- Comments were removed from all Go, Python, shell and YAML files. The statements of the claims files are unchanged, and the content of
  their comments is in `CLAIMS.md`. The hashes in `results/**/claims.sha256` and `results/policy_fix_diag/results.sha256` were taken from
  the files before this step, so files without their comments do not match them. The original files are available from the author.
- A local directory prefix was removed from the field with the path of the trace in `results/timers_pilot` and from one header line of
  `results/policy_fix_diag/ordered_sum.patch`. No measured value was changed.
- Two notes in `results/` were translated into English, and two were reworded in one sentence each.
- Batch files of the cluster and compiled programs are left out.
