package main

import (
	"math"
	"strings"
)

const (
	capMax = 5000
	capRef = 0.1
)

func (s *Sim) limit(b *Block) int {
	if !s.p.CapMu {
		return s.p.Batch
	}
	j := b.round > 0
	x := float64(s.p.Batch) * math.Max(1, turn(j, b.m)/turn(j, capRef))
	return int(math.Min(capMax, x))
}

func carms(p Params, name string, guard int, only ...string) []Params {
	var ps []Params
	for _, a := range only {
		q := p
		q.Name = name + "/" + a
		switch a {
		case "off400":
		case "off5000":
			q.Batch = capMax
		case "rota5000":
			q.Batch, q.Rota = capMax, true
		case "noR7cap":
			q.Rota, q.Meas, q.CapMu = true, true, true
		case "all400":
			q.Rota, q.Meas, q.Guard = true, true, guard
		case "allcap", "idle":
			q.Rota, q.Meas, q.CapMu, q.Guard = true, true, true, guard
		default:
			panic(a)
		}
		ps = append(ps, q)
	}
	return ps
}

func capSlow(guard int) []Params {
	var ps []Params
	for _, f := range []float64{0, 0.10} {
		ps = append(ps, carms(measBase(20, f), "x20/F"+num(f), guard, "off400", "off5000", "rota5000", "noR7cap", "all400", "allcap")...)
	}
	return ps
}

func capLoad(guard int) []Params {
	var ps []Params
	for _, r := range []float64{15, 30, 90} {
		p := measBase(20, 0.10)
		p.Rate = r
		ps = append(ps, carms(p, "x20/r"+num(r), guard, "off5000", "allcap")...)
	}
	return ps
}

func capHostile(guard int) []Params {
	var ps []Params
	for _, p := range measHostile(guard) {
		h := strings.Split(p.Name, "/")
		if h[0] == "switch" && h[2] == "off" {
			p.Rota, p.Meas, p.Guard = false, false, 0
			ps = append(ps, carms(p, "switch/"+h[1], guard, "all400", "allcap")...)
			p.Attack = ""
			ps = append(ps, carms(p, "switch/"+h[1], guard, "idle")...)
		}
	}
	return ps
}

func capLate(guard int) []Params {
	var ps []Params
	for _, x := range []float64{1, 20} {
		p := measBase(x, 0.10)
		p.ByzMode = "late"
		ps = append(ps, carms(p, "x"+num(x), guard, "off5000", "allcap")...)
	}
	return ps
}

func capNormal(guard int) []Params {
	var ps []Params
	for _, f := range []float64{0, 0.10} {
		ps = append(ps, carms(measBase(1, f), "x1/F"+num(f), guard, "all400", "allcap")...)
	}
	return ps
}

func capGate(n, guard int) []Params {
	ps := measGate(n, guard)
	for i := range ps {
		ps[i].CapMu = true
	}
	return ps
}
