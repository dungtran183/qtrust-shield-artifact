package main

import "strings"

func arms(p Params, name string, guard int, alone bool) []Params {
	var ps []Params
	add := func(arm string, g int, rota bool) {
		q := p
		q.Name, q.Guard, q.Rota = strings.Replace(name, "*", arm, 1), g, rota
		ps = append(ps, q)
	}
	add("off", 0, false)
	if alone {
		add("rota", 0, true)
	}
	add("r7", guard, false)
	add("r7rota", guard, true)
	return ps
}

func rotaMain(guard int, hostile bool) []Params {
	var ps []Params
	for _, p := range guarded(guard) {
		if p.F == 0 || p.Guard > 0 || strings.HasPrefix(p.Name, "hostile/") != hostile {
			continue
		}
		if strings.HasPrefix(p.Name, "benign/none/") || strings.HasPrefix(p.Name, "hostile/idle/") {
			ps = append(ps, p)
			continue
		}
		ps = append(ps, arms(p, strings.Replace(p.Name, "/off/", "/*/", 1), guard, hostile)...)
	}
	return ps
}

func rotaOnset(guard int) []Params {
	var ps []Params
	for _, p := range onset(guard) {
		switch p.Name {
		case "stay":
			for _, r := range []bool{false, true} {
				q := p
				q.Rota, q.Name = r, map[bool]string{false: "stay/off", true: "stay/rota"}[r]
				ps = append(ps, q)
			}
		default:
			for _, r := range []bool{false, true} {
				q := p
				q.Rota, q.Name = r, p.Name+map[bool]string{false: "/r7", true: "/r7rota"}[r]
				ps = append(ps, q)
			}
		}
	}
	return ps
}

func rotaPrice(guard int) []Params {
	var ps []Params
	for _, p := range priceR7(guard) {
		switch {
		case strings.HasPrefix(p.Name, "pbft/"):
			ps = append(ps, p)
		case strings.HasPrefix(p.Name, "jolteon/"):
			ps = append(ps, arms(p, strings.Replace(p.Name, "jolteon", "jolteon-*", 1), guard, true)...)
		}
	}
	return ps
}

func rotaSlow(guard int) []Params {
	var ps []Params
	for _, x := range []struct {
		n string
		v float64
	}{{"x3", 3}, {"x5", 5}, {"x10", 10}} {
		for _, f := range []string{"F0", "F0.1"} {
			p := base()
			p.Proto, p.Accts, p.StateMB, p.EpochH, p.Dur, p.Drain, p.Rate = pJolt, 10000, 100, 60, 180, 1800, 60
			p.ByzMode, p.Streams, p.Slow, p.XTimeout = "silent", true, x.v, 4*x.v
			p.F = map[string]float64{"F0": 0, "F0.1": 0.10}[f]
			ps = append(ps, arms(p, x.n+"/*/"+f, guard, true)...)
		}
	}
	return ps
}

func rotaGate(n, guard int) []Params {
	ps := guardGate(n, guard)
	for i := range ps {
		ps[i].Rota, ps[i].Drain = true, 900
	}
	return ps
}
