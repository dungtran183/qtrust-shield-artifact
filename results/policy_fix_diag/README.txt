Diagnosis after campaign C (2026-12-31). Not part of the claims. All runs here use windows of campaign C.

1. The simulator is not fully deterministic. View.decay (code/cmd/qsim/place.go) adds weights in the order of a Go map, which is random, so
   the last bits of the sum differ between executions. The statement "the simulator is deterministic" in claims_revision_policy_fix.yaml is wrong
   for policies that use this view.
   - seed1228_locked_*: the run k4/F0.1/poisoned/drain, seed 1228, high load, repeated with the locked program: 3 times with 900 s and twice
     with 7200 s. No two are alike. Those with 7200 s, like the recorded repetition, end with nothing open.
   - seed1228_ordered_*: the same with ordered_sum.patch: all repetitions are identical, and 7200 s continues 900 s.
   - repeat_120: 120 runs of the main load (seeds 1201 to 1210) repeated with the locked program and compared field by field (compare.py):
     learned policy 100 of 100 identical, poisoned policy 11 of 20 different.
   - repeat_learned_drain_6x3: learned/drain with 10 percent silent, 6 seeds, 3 repetitions each: same mean latency as recorded.
   idle and clpa do not use this code. The 7 repetitions of campaign A (policy_diag/open7200.jsonl) do continue the recorded runs.
   The patch was applied to code/ after campaign C (2026-12-31), with the test TestViewOrder, which fails without it. The locked sources are
   those in ../revision_20261229/claims.sha256.
   - repeat_patched_100: the 100 runs of the learned policies in repeat_120, repeated with the patched program: all identical to the record.
2. C3, latency with 10 percent silent, main load: mean -0.975 s, median -0.774 s, lower than idle in 28 of 30 windows. The interval is wide because
   of windows 1208 (55.8 against 66.2 s) and 1228 (19.9 against 10.4 s), where a committee stands still for 1.5 to 3 minutes. This describes
   the miss; it does not change the verdict.
3. Against the claim's direction: with 10 percent silent and without resubmission the new check has a higher mean latency than the old one,
   +1.957 s [+0.025, +5.255], median +0.018 s; windows 1208 (+41.8 s) and 1228 (+13.8 s) make up most of it.
4. The cause of the standstill in windows 1208 and 1228: an epoch closes only when every cross-shard transaction is decided, and the timeout of
   the commit protocol doubled in every view. Five silent coordinators in a row cost 4 (2^5 - 1) = 124 s (measured 122 s in window 1228), six
   252 s (measured 247 s in window 1208). It occurs in every arm, idle included. Remedy and new claims: claims_revision_timers.yaml.
