Diagnostics after campaign A (results/policy). Used for no claim; the locked sources are unchanged.
locks_seed1101.txt  one account, the hottest, stays locked 99 s and causes 94 percent of the aborts at locks (learned/resubmit, no faults).
open7200.jsonl      the 7 runs of plhigh with open work, repeated with a final phase of 7200 s: nothing open, no violation.
candidate_fix.patch R5 does not count votes on an account that is already locked for this very migration, because they can only be abort votes.
old, new, idle      locked code, candidate fix and no policy on 12 windows of the validation part, main load.
attack_fix.jsonl    attack of gate R5 against the candidate fix: 14 runs, no violation, nothing open.
With 10 percent silent validators seed 10 has long outages. They also occur without any policy (64.6 and 49.5 percent in time), so they do not
come from the fix alone; the locked code happened to avoid them. Paired with no policy, the fix loses at most 0.27 points in any window there.
