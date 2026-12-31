package main

import "fmt"

func controls() []Params {
	var ps []Params
	for _, c := range []string{"flat-jolteon", "ep-jolteon"} {
		p := base()
		p.Name, p.Accts, p.StateMB, p.Dur, p.Proto = c, 10000, 100, 120, pJolt
		if c == "ep-jolteon" {
			p.EpochH = 60
		}
		ps = append(ps, p)
	}
	return faults(0.10, ps)
}

func scopes(n int) []Params {
	var ps []Params
	add := func(name string, f func(*Rules)) {
		p := base()
		p.N, p.Attack, p.EpochH, p.Rho, p.Name = n, "havoc", 40, 1, name
		p.Rules = Rules{CertLock: true, LateGuard: true, Carry: true}
		f(&p.Rules)
		ps = append(ps, p)
	}
	add("switching", func(r *Rules) { r.R1, r.R2 = true, true })
	add("membership", func(r *Rules) { r.R3, r.R4 = true, true })
	add("migration", func(r *Rules) { r.R5 = true })
	add("switching+membership", func(r *Rules) { r.R1, r.R2, r.R3, r.R4 = true, true, true, true })
	add("switching+migration", func(r *Rules) { r.R1, r.R2, r.R5 = true, true, true })
	add("full", func(r *Rules) { *r = full })
	add("proposer-filter", func(r *Rules) { *r = full; r.FilterOnly = true })
	ps[len(ps)-1].ByzMode = "push"
	add("full-push", func(r *Rules) { *r = full })
	ps[len(ps)-1].ByzMode = "push"

	for _, a := range []string{"weak-quorum", "move", "migrate"} {
		for _, only := range []bool{true, false} {
			p := base()
			p.N, p.Attack, p.ByzMode, p.Name = n, a, "push", "directed-full/"+a
			if p.Rules.FilterOnly = only; only {
				p.Name = "directed-filter/" + a
			}
			ps = append(ps, p)
		}
	}
	return ps
}

func load() []Params {
	var ps []Params
	for _, rate := range []float64{300, 400, 500, 600, 700} {
		for _, c := range []string{"off", "on"} {
			p := base()
			p.Name, p.Rate, p.Accts, p.Batch, p.F, p.ByzMode = fmt.Sprintf("r%g/%s", rate, c), rate, 10000, 2000, 0, "silent"
			p.Dur, p.Drain = 40, 20
			if c == "off" {
				p.Rules = Rules{CertLock: true, LateGuard: true, Carry: true}
			}
			ps = append(ps, p)
		}
	}
	return ps
}

func xto() []Params {
	var ps []Params
	for _, x := range []float64{4, 8, 16, 32} {
		for _, proto := range []int{pPBFT, pJolt} {
			p := base()
			p.Name, p.Accts, p.StateMB, p.Dur, p.Proto, p.XTimeout = fmt.Sprintf("p%d/x%g", proto, x), 10000, 100, 120, proto, x
			p.Drain, p.ByzMode = 120, "silent"
			ps = append(ps, p)
		}
	}
	return ps
}

func learned() []Params {
	var ps []Params
	for _, c := range []string{"pbft", "jolteon", "learn-stop", "learn-epoch", "learn-now", "poison-stop", "poison-now"} {
		p := base()
		p.Name, p.Accts, p.StateMB, p.Dur, p.Batch, p.EpochH = c, 10000, 100, 300, 100, 60
		p.Rate, p.RateHi, p.Phase = 60, 150, 50
		switch c {
		case "jolteon":
			p.Proto = pJolt
		case "learn-stop", "learn-epoch", "learn-now":
			p.Agent = "learn"
		case "poison-stop", "poison-now":
			p.Agent = "poison"
		}
		p.SwEpoch = c == "learn-epoch"
		if c == "learn-now" || c == "poison-now" {
			p.Rules.R2 = false
		}
		ps = append(ps, p)
	}
	return faults(0.10, ps)
}

func protoTwin() []Params {
	var ps []Params
	for _, n := range []int{4, 7, 16} {
		for _, pr := range []int{0, pJolt} {
			p := base()
			p.Name = fmt.Sprintf("%s-n%d", map[int]string{0: "pbft", pJolt: "jolteon"}[pr], n)
			p.K, p.N, p.F, p.Proto, p.Rate, p.Accts, p.Batch, p.Dur, p.Drain, p.EpochH = 2, n, 0, pr, 30, 2000, 400, 25, 15, 0
			ps = append(ps, p)
		}
	}
	p := ps[2]
	p.Name, p.SwEvery = "switch-n7", 5
	return append(ps, p)
}

func protoTwin2() []Params {
	ps := protoTwin()
	for i := range ps {
		ps[i].Dur, ps[i].Drain = 35, 40
	}
	return ps
}

func drained() []Params {
	var ps []Params
	for _, p := range priceR5() {
		if len(p.Name) > 10 && p.Name[2:9] == "/freeze" && p.MigRate > 0 {
			p.Rules.Drain, p.Name = true, p.Name[:3]+"drain"+p.Name[9:]
			ps = append(ps, p)
		}
	}
	for _, n := range []int{16, 64} {
		for _, p := range gate(n) {
			if p.Name == "R5/shield" {
				p.Rules.Drain, p.Name = true, fmt.Sprintf("attack/n%d", n)
				ps = append(ps, p)
			}
		}
	}
	for i := len(ps) - 1; i >= 0; i-- {
		if p := ps[i]; p.MigRate == 5 || p.Name == "attack/n16" {
			p.Name, p.EpochH, p.StateMB, p.Dur = "epochs/"+p.Name, 60, 100, 120
			ps = append(ps, p)
		}
	}
	return ps
}
