# Runs added on 2026-12-29, all after the results of the main campaign (522606) were known

Constants: `-tv 38.6 -sv 117`, measured on the compute node. Code: `code/cmd/qsim/post.go`, `code/cmd/qsim/agent.go`.
Reason for the Jolteon controls: in experiment r2 the runs without a switch use PBFT only, while the runs with switches alternate between PBFT and Jolteon.

| File | Command | Question |
|---|---|---|
| controls | `-exp controls -first 301 -seeds 30` | runs that stay on Jolteon |
| repro | two seeds of `e20/flat-stop/F0.1` repeated | all fields equal the log of the compute node, except elapsed time |
| scope16, scope64 | `-exp scope16 -first 301 -seeds 30`, `-exp scope64 -first 301 -seeds 10` | shield that covers one class of commands, or check by the proposer only |
| load | `-exp load -first 301 -seeds 10` | cost of the shield near saturation |
| xto | `-exp xto -first 301 -seeds 20` | abort rate against the timeout of the commit protocol |
| learn | `-exp learn -first 301 -seeds 20` | learned protocol selector, also with inverted reward |
| proto | `code/run_proto.sh` | prototype over TCP; the four claims of `claims_proto.yaml` were met |
| proto16 | `code/run_proto16.sh` | added after proto: 2 shards of 16 validators (32 processes), 5 seeds per configuration |
| proto_sim | `-exp proto -first 301 -seeds 10` | the same configurations in the simulator |
| drain | `-exp drain -first 301 -seeds 30` | lock an account and wait for its open transactions instead of refusing; paired with `r5/freeze` of 522606 |

## Corrections and repeated runs
- scope: in the first run the filter at the proposer looked safe in 30 of 30 runs, because Byzantine leaders always sent two different blocks and
  no block got enough votes. The behaviour `push` (one block with the forbidden command to everybody) was added and everything was repeated; only the last run is kept.
- learn: the load of 150 transactions per second was chosen with seeds 1 and 2 (200 overloads both protocols). These seeds are not in the results.
- proto: the first start failed because of a space in a path (all lanes shared one port); no run completed and no data were dropped. The file holds the second start, 80 runs.
- Reproducibility: 48 lines of 522606 repeated on an ARM laptop give the same counts; times differ by rounding (relative difference below 1e-13).
- drain: seed 1 was used to test the code and is not in the results. The first version had an error: a hostile controller could lock accounts and never send the
  migration. The lock now carries the migration, and all runs were repeated. `attack/n16` and `attack/n64` attack this variant with the gate of R5.
  Second error: a lock still held while an epoch boundary was pending never ended (5 to 43 open migrations per run, 2 seeds per configuration). The shard now drops
  all locks when a boundary starts to wait. The configurations `epochs/...` (60 heights per epoch, 120 s, 30 seeds) measure the corrected version. Of the rows without
  epochs, 7 were repeated and agree in all fields, so they were kept.
  `epochs/m5/drain/F0.1` uses `-drain 900`. With the default of 60 s, 13 of 30 runs ended with open migrations (123 in all), because an epoch boundary with silent
  validators can take up to 70 s; those runs are not in the file. With 900 s none is open, while the version with the error (seed 305) still leaves 11.
