Pilot runs of claims_revision_timers.yaml, on validation windows (val_*) and on synthetic accounts with seeds 1 to 20. Not part of any result.
base: one doubling per view (as in all earlier campaigns). x4, x8, x128: commit protocol with one doubling per 4, 8, 128 views and catch-up. x4 was chosen.
val: 12 validation windows, 10 percent silent. slow, more: slow networks. xto4, morexto4: first commit timeout of 4 s not adapted to the slow network.
high, gate16, gate64: high load and attacks, stopped early. same: four runs of campaign C repeated with the option off, all identical.
rotation: one doubling per 128 views, commit (x) and also PBFT (xv). pbft_views: PBFT alone (v) or with the commit protocol (xv4, xv8). All rejected.
