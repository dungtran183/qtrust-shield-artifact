Campaign of claims_revision_policy.yaml: 1,480 runs, seeds from 1101, on the test part of the trace (blocks 10.10 to 10.20 M).
Change of place after locking: the claims file says that the locked job on the cluster reads the test part first. That job (Slurm 532182) was
cancelled while pending and read nothing. The same locked sources, networks, loads and script run on a laptop (Apple silicon, 5 workers), and the test file was copied there after the lock. Claims, margins, arms and seeds are unchanged.
