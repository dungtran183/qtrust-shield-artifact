package main

import "fmt"

func (s *Sim) failed(b *Block) int32 {
	switch {
	case b.after || b.round == 0:
		return 0
	case b.round < 0:
		return -b.round - 1
	}
	return b.round - max32(s.roundIn(b.parent, b.inst), 0) - 1
}

func max32(a, b int32) int32 {
	if a > b {
		return a
	}
	return b
}

func (s *Sim) onHold(sh, f int32) bool {
	return s.p.Guard > 0 && (f >= int32(s.p.Guard) || s.epoch <= s.holdTo[sh])
}

func (s *Sim) mustFall(sh, h int32, inst int16, hold bool) bool {
	return hold && inst == s.instNo[sh] && s.proto[sh] != pPBFT && s.ckpt(h) && !(s.p.SwEpoch && s.next[sh].fb)
}

func (s *Sim) count(sh int32, b *Block) {
	if s.p.Guard == 0 || int(sh) >= s.p.K {
		return
	}
	s.failR[sh] += s.evidence(b)
	if s.failR[sh] >= int32(s.p.Guard) && s.holdTo[sh] < s.epoch+1 {
		s.holdTo[sh] = s.epoch + 1
		s.res.Holds++
	}
}

func guarded(guard int) []Params {
	var ps []Params
	for _, p := range compose() {
		var h, m string
		for i := range p.Name {
			if p.Name[i] == '/' {
				h, m = p.Name[:i], p.Name[i+1:]
				break
			}
		}
		if len(m) < 6 || m[:6] != "refuse" {
			continue
		}
		if p.F == 0 {
			p.Drain = 120
		}
		q := p
		q.Name = "benign/" + h + "/off" + m[6:]
		ps = append(ps, q)
		if h != "none" {
			q.Guard, q.Name = guard, "benign/"+h+"/on"+m[6:]
			ps = append(ps, q)
		}
	}
	for _, p := range compromised() {
		if p.Attack != "" && p.Attack != "storm-switch" && p.Attack != "storm-all" {
			continue
		}
		for _, g := range []int{0, guard} {
			q := p
			q.Streams, q.Guard, q.Drain = true, g, 900
			if q.F == 0 {
				q.Drain = 120
			}
			q.Name = fmt.Sprintf("hostile/%s/%s%s", hname(p.Attack), map[bool]string{true: "on", false: "off"}[g > 0], p.Name[len(p.Name)-suffix(p.Name):])
			if p.Attack == "" && g > 0 {
				continue
			}
			ps = append(ps, q)
		}
	}
	return ps
}

func hname(a string) string {
	if a == "" {
		return "idle"
	}
	return a[6:]
}

func suffix(n string) int {
	for i := len(n) - 1; i >= 0; i-- {
		if n[i] == '/' {
			return len(n) - i
		}
	}
	return 0
}

func guardGate(n, guard int) []Params {
	var ps []Params
	for _, p := range gate(n) {
		if len(p.Name) > 7 && p.Name[len(p.Name)-7:] == "/shield" {
			p.Guard, p.Name = guard, fmt.Sprintf("n%d/%s", n, p.Name)
			ps = append(ps, p)
			p.EpochH, p.StateMB, p.SwEvery, p.Name = 40, 10, 7, p.Name+"/switching"
			ps = append(ps, p)
		}
	}
	return ps
}

func onset(guard int) []Params {
	var ps []Params
	for _, h := range []string{"stay", "any", "ckpt10", "ckpt30", "epoch"} {
		p := base()
		p.Name, p.Proto, p.Accts, p.StateMB, p.EpochH, p.Dur, p.Drain = h, pJolt, 10000, 100, 60, 180, 900
		p.F, p.ByzMode, p.Onset, p.Streams, p.Guard = 0.10, "silent", 60, true, guard
		switch h {
		case "stay":
			p.Guard = 0
		case "ckpt10":
			p.Ckpt = 10
		case "ckpt30":
			p.Ckpt = 30
		case "epoch":
			p.SwEpoch = true
		}
		ps = append(ps, p)
	}
	return ps
}

func priceR7(guard int) []Params {
	var ps []Params
	for _, f := range []float64{0, 0.02, 0.05} {
		for _, c := range []string{"pbft", "jolteon", "jolteon-r7"} {
			p := base()
			p.Name, p.Accts, p.Batch, p.EpochH, p.StateMB, p.Dur = fmt.Sprintf("%s/F%g", c, f), 10000, 100, 60, 100, 300
			p.Rate, p.RateHi, p.Phase, p.F, p.ByzMode, p.Streams = 60, 150, 50, f, "silent", true
			if c != "pbft" {
				p.Proto = pJolt
			}
			if c == "jolteon-r7" {
				p.Guard = guard
			}
			ps = append(ps, p)
		}
	}
	return ps
}
