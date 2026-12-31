package main

import "fmt"

var noShield = Rules{CertLock: true, LateGuard: true, Carry: true}

func cost(k int, f float64, rates []float64) []Params {
	var ps []Params
	for _, rate := range rates {
		for _, c := range []string{"off", "on"} {
			p := base()
			p.K, p.Rate, p.Accts, p.Batch, p.Streams = k, rate, 10000, 1000, true
			p.Name = fmt.Sprintf("k%d/r%g/%s", k, rate, c)
			if c == "off" {
				p.Rules = noShield
			}
			ps = append(ps, p)
		}
	}
	return faults(f, ps)
}

func sustain() []Params {
	var ps []Params
	for rate := 400.0; rate <= 540; rate += 20 {
		for _, c := range []string{"off", "on"} {
			p := base()
			p.Name, p.Rate, p.Accts, p.Batch, p.F, p.ByzMode, p.Streams = fmt.Sprintf("r%g/%s", rate, c), rate, 10000, 2000, 0, "silent", true
			p.Dur, p.Drain = 60, 30
			if c == "off" {
				p.Rules = noShield
			}
			ps = append(ps, p)
		}
	}
	return ps
}

func migration() []Params {
	var ps []Params
	for _, r := range []float64{1, 2, 5} {
		for _, c := range []string{"freeze", "instant", "drain"} {
			p := base()
			p.Name, p.MigRate, p.Accts, p.Hot, p.Streams = fmt.Sprintf("m%g/%s", r, c), r, 10000, 2, true
			p.Rules.R5, p.Rules.Drain = c != "instant", c == "drain"
			ps = append(ps, p)
		}
	}
	return faults(0.10, ps)
}

func compose() []Params {
	var ps []Params
	for _, h := range []string{"none", "any", "ckpt10", "ckpt30", "epoch"} {
		for _, m := range []string{"refuse", "drain"} {
			p := base()
			p.Name, p.Accts, p.StateMB, p.EpochH, p.Dur = h+"/"+m, 10000, 100, 60, 120
			p.SwEvery, p.MigRate, p.Streams = 20, 5, true
			p.Drain = 900
			switch h {
			case "none":
				p.SwEvery = 0
			case "ckpt10":
				p.Ckpt = 10
			case "ckpt30":
				p.Ckpt = 30
			case "epoch":
				p.SwEpoch = true
			}
			p.Rules.Drain = m == "drain"
			ps = append(ps, p)
		}
	}
	return faults(0.10, ps)
}

func composeAttack() []Params {
	var ps []Params
	for _, a := range []string{"havoc", "migrate", "storm-switch"} {
		p := base()
		p.N, p.Attack, p.EpochH, p.Rho, p.Name, p.Streams = 16, a, 40, 1, "attack/"+a, true
		p.Ckpt, p.Rules.Drain = 10, true
		ps = append(ps, p)
	}
	return ps
}

func drawTest(n int) {
	for _, c := range []struct {
		n int
		f float64
	}{{16, 0.16}, {64, 0.22}} {
		p := base()
		p.N, p.F, p.Seed, p.Streams = c.n, c.f, 1, true
		s := NewSim(p, 0, 0)
		s.res.Draws, s.res.BadDraws = 0, 0
		for i := 0; i < n; i++ {
			s.assign(p.K * p.N)
		}
		fmt.Printf("{\"k\":%d,\"n\":%d,\"F\":%g,\"seed\":1,\"draws\":%d,\"bad\":%d}\n", p.K, c.n, c.f, s.res.Draws, s.res.BadDraws)
	}
}
