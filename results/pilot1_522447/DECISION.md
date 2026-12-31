# Pilot against claims.yaml (2026-12-28)

`claims.yaml` was written before the run and not edited. This is a pilot; the paper uses none of its numbers.

| Claim | Result |
|---|---|
| C1 | met: 0 of 360 runs with the shield have a violation |
| C2 | met: every removed rule leads to violations (gate16 and gate64) |
| C3 | met: to2pc violates safety in every run of delay and stall; mad, sbac and ahl never do |
| C4 | met for the time locks are held (stall: -19.9 s with 4 shards, -3.8 s with 16), but the abort rate is 42 and 12 percentage points higher |
| C5 | mad is not clearly better than sbac for benign, silent, hot and delay; its abort rate is higher in every scenario except benign |
| C6 | explored completely without a violation: n=4 (3 and 4 views), n=7 and n=8 (3 views), n=10 (2 views). n=10 with 3 views and n=7 with 4 views reached the limit of states: no conclusion |

Decision, by the `decision_rule` of the file: the shield is the focus, and MAD-RAPID is not presented as an improvement.
