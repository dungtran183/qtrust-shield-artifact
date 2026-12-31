package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var (
	trPrefix = flag.String("trace", "", "prefix of a trace written by cmd/trace")
	trLo     = flag.Int("trlo", 0, "first transfer that may be used")
	trHi     = flag.Int("trhi", 0, "end of the transfers that may be used (0 = all)")
	netDir   = flag.String("nets", "", "directory with learned1.json to learned3.json and poisoned1.json to poisoned3.json")
	plRate   = flag.Float64("rate", 100, "transactions per second and shard of the placement experiments")
	plWins   = flag.Int("wins", 0, "number of windows (0 = the default of the experiment)")
	winOff   = flag.Int("winoff", 0, "shift of all windows in transfers")
	seed0    = flag.Uint64("seed0", 1, "training seed")
	poison   = flag.Bool("poison", false, "negate the reward")
	iters    = flag.Int("iters", 60, "training iterations")
	plK      = flag.Int("k", 4, "number of shards (quick)")
	netOut   = flag.String("netout", "", "file for the trained network")
)

func plBase(k int, f float64, guard, first, wins int) Params {
	p := base()
	p.K, p.Proto, p.StateMB, p.EpochH, p.Dur, p.Drain, p.Rate = k, pJolt, 100, 300, 600, 900, *plRate
	p.Batch, p.ByzMode, p.Streams, p.F = 1000, "silent", true, f
	p.Guard, p.Rota, p.Meas = guard, true, true
	p.Trace, p.TrLo, p.TrHi, p.Wins, p.Win0 = *trPrefix, *trLo, *trHi, wins, first
	p.WinOff = *winOff
	p.Every, p.MigMax, p.Policy = 30, 150, "idle"
	if *plWins > 0 {
		p.Wins = *plWins
	}
	return p
}

func plArm(p Params, pol, mode string) Params {
	p.Policy = pol
	if strings.HasPrefix(mode, "resubmit") {
		p.Retry = 5
	}
	if pol == "idle" {
		p.Name += "/idle"
		if p.Retry > 0 {
			p.Name += "/resubmit"
		}
		return p
	}
	p.Name += "/" + pol + "/" + mode
	p.Ideal, p.Rules.Drain = mode == "ideal", mode != "ideal" && mode != "refuse"
	p.Rules.LockStrict = strings.HasSuffix(mode, "-strict")
	return p
}

func plMain(guard, first int) []Params {
	var ps []Params
	for _, f := range []float64{0, 0.10} {
		p := plBase(4, f, guard, first, 30)
		p.Name = "k4/F" + num(f)
		ps = append(ps, plArm(p, "idle", ""))
		for _, pol := range []string{"clpa", "learned"} {
			for _, m := range []string{"ideal", "drain", "refuse"} {
				ps = append(ps, plArm(p, pol, m))
			}
		}
		ps = append(ps, plArm(p, "poisoned", "drain"), plArm(p, "idle", "resubmit"), plArm(p, "learned", "resubmit"))
	}
	return ps
}

func plFix(guard, first int) []Params {
	ps := plMain(guard, first)
	for _, f := range []float64{0, 0.10} {
		p := plBase(4, f, guard, first, 30)
		p.Name = "k4/F" + num(f)
		ps = append(ps, plArm(p, "learned", "drain-strict"), plArm(p, "learned", "resubmit-strict"))
	}
	return ps
}

func lockGate(guard int) []Params {
	var ps []Params
	for _, n := range []int{16, 64} {
		for _, a := range []string{"migrate", "havoc"} {
			p := base()
			p.N, p.Attack, p.EpochH, p.StateMB, p.Dur, p.Drain, p.Streams = n, a, 60, 100, 120, 900, true
			p.Guard, p.Rota, p.Meas, p.Rules.Drain, p.Name = guard, true, true, true, fmt.Sprintf("n%d/%s", n, a)
			if a == "havoc" {
				p.Rho = 1
			}
			ps = append(ps, p)
		}
	}
	return ps
}

func plScale(guard, first int) []Params {
	p := plBase(16, 0, guard, first, 10)
	p.Name = "k16/F0"
	ps := []Params{plArm(p, "idle", "")}
	for _, m := range []string{"ideal", "drain", "refuse"} {
		ps = append(ps, plArm(p, "learned", m))
	}
	return ps
}

func plSustain(guard, first int, rates []float64) []Params {
	var ps []Params
	for _, r := range rates {
		p := plBase(4, 0, guard, first, 10)
		p.Rate, p.Dur, p.Name = r, 300, "r"+num(r)
		ps = append(ps, plArm(p, "idle", ""), plArm(p, "learned", "ideal"), plArm(p, "learned", "drain"))
	}
	return ps
}

var sustainRates = []float64{5, 10, 15, 20, 25, 30, 35, 40}

func withNet(p Params) Params {
	if p.Policy == "learned" || p.Policy == "poisoned" {
		p.Net = filepath.Join(*netDir, fmt.Sprintf("%s%d.json", p.Policy, (int(p.Seed)-p.Win0)%3+1))
	}
	return p
}

func trainMain() {
	c := trainCfg{prefix: *trPrefix, lo: *trLo, hi: *trHi, per: int(*plRate * 4 * 30), k: 4, max: 150, rounds: 26, iters: *iters, envs: 8, seed: *seed0, sign: 1}
	if *poison {
		c.sign = -1
	}
	train(c, *netOut)
}

func quickMain() {
	n := *plWins
	if n == 0 {
		n = 6
	}
	for _, k := range []int{*plK} {
		per := int(*plRate * float64(k) * 30)
		for _, pol := range []string{"idle", "clpa", "learned", "poisoned"} {
			var c, b []float64
			for i := 0; i < n; i++ {
				p := withNet(Params{K: k, Trace: *trPrefix, MigMax: 150, Policy: pol, Seed: uint64(i)})
				if p.Net != "" {
					if _, err := os.Stat(p.Net); err != nil {
						continue
					}
				}
				x, y := quick(p, *trLo+i*(*trHi-*trLo-20*per)/n, 20, per)
				c, b = append(c, x), append(b, y)
			}
			fmt.Printf("k=%d %-9s cross %.1f%% imbalance %.2f %v\n", k, pol, 100*mean(c), mean(b), len(c))
		}
	}
}
