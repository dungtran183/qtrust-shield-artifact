package main

import (
	"crypto/ed25519"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

func pct(a []float64, p float64) float64 {
	if len(a) == 0 {
		return -1
	}
	sort.Float64s(a)
	return a[int(p*float64(len(a)-1))]
}
func mean(a []float64) float64 {
	if len(a) == 0 {
		return -1
	}
	t := 0.0
	for _, x := range a {
		t += x
	}
	return t / float64(len(a))
}

func verifyCost() float64 {
	pk, sk, _ := ed25519.GenerateKey(nil)
	m := make([]byte, 200)
	sg := ed25519.Sign(sk, m)
	best := 1.0
	for r := 0; r < 5; r++ {
		t := time.Now()
		for i := 0; i < 2000; i++ {
			ed25519.Verify(pk, m, sg)
		}
		if d := time.Since(t).Seconds() / 2000; d < best {
			best = d
		}
	}
	return best
}

func shieldCost() float64 {
	const nt, na = 1 << 20, 1 << 18
	done := make(map[uint64]uint8, nt)
	acct := make(map[uint64][3]int32, na)
	r := Rng(5)
	for i := 0; i < nt; i++ {
		done[r.u()] = 1
	}
	keys := make([]uint64, na)
	for i := range keys {
		keys[i] = r.u()
		acct[keys[i]] = [3]int32{-1, 0, int32(i & 7)}
	}
	best := 1.0
	sink := 0
	for rep := 0; rep < 5; rep++ {
		t := time.Now()
		for i := 0; i < 1<<18; i++ {
			h := r.u()
			if _, ok := done[h]; ok {
				sink++
			}
			a, b := acct[keys[h&(na-1)]], acct[keys[(h>>20)&(na-1)]]
			if a[0] >= 0 || b[0] >= 0 || a[1] != 0 || h&255 == uint64(a[2]) {
				sink++
			}
		}
		if d := time.Since(t).Seconds() / (1 << 18); d < best {
			best = d
		}
	}
	if sink < 0 {
		panic("unreachable")
	}
	return best
}

var full = Rules{R1: true, R2: true, R3: true, R4: true, R5: true, CertLock: true, LateGuard: true, Carry: true}

func base() Params {
	return Params{K: 4, N: 64, F: 0.10, Commit: "mad", Rules: full, ByzMode: "equiv", Rate: 60, Cross: 0.1, Hot: 1,
		Accts: 2000, Batch: 400, Dur: 60, Drain: 60, XTimeout: 4}
}

func gate(n int) []Params {
	var out []Params
	add := func(name, attack string, f func(*Params)) {
		for _, on := range []bool{true, false} {
			if on && len(name) > 2 && name[:2] == "R5" {
				continue
			}
			p := base()
			p.N, p.Attack = n, attack
			f(&p)
			if on {
				p.Rules = full
				p.Name = name + "/shield"
			} else {
				p.Name = name + "/removed"
			}
			out = append(out, p)
		}
	}
	add("R1", "weak-quorum", func(p *Params) { p.Rules.R1 = false })
	add("R2", "switch-now", func(p *Params) { p.Rules.R2 = false; p.GST = 60 })
	add("R3", "move", func(p *Params) { p.Rules.R3 = false })
	add("R4", "redraw", func(p *Params) {
		p.Rules.R4 = false
		p.Dur = 120
		p.F = 0.16
		if n == 64 {
			p.F = 0.22
		}
	})
	add("R5", "migrate", func(p *Params) { p.Rules.R5 = false })
	add("R5pre", "migrate", func(p *Params) { p.Rules.R5Pre = true })
	add("R5nofreeze", "migrate", func(p *Params) { p.Rules.R5NoFreeze = true })
	add("R5noref", "migrate", func(p *Params) { p.Rules.R5NoRef = true })
	add("lock", "delay-dc", func(p *Params) { p.Rules.CertLock = false; p.GST = 60 })
	add("V", "", func(p *Params) {
		p.Rules.LateGuard = false
		p.Hot = 10
		p.Cross = 0.3
		if n == 64 {
			p.Rate, p.Batch = 20, 100
		}
		p.ByzMode = "silent"
		p.XTimeout = 2
	})
	add("carry", "hide-dc", func(p *Params) { p.Rules.Carry = false; p.GST = 60 })
	h := base()
	h.N, h.Attack, h.Name, h.EpochH, h.Rho = n, "havoc", "havoc/shield", 40, 1
	out = append(out, h)
	h.EpochH, h.Rho = 0, 0
	h.Rules = Rules{CertLock: true, LateGuard: true, Carry: true}
	h.Name = "havoc/none"
	return append(out, h)
}

func faults(f float64, ps []Params) []Params {
	var out []Params
	for _, p := range ps {
		p.ByzMode = "silent"
		for _, z := range []float64{0, f} {
			q := p
			q.F = z
			q.Name = fmt.Sprintf("%s/F%g", p.Name, z)
			out = append(out, q)
		}
	}
	return out
}

func overhead(k int, f float64, rates []float64) []Params {
	var ps []Params
	for _, rate := range rates {
		for _, c := range []string{"off", "on", "benign"} {
			p := base()
			p.K, p.Rate, p.Accts, p.Batch = k, rate, 10000, 1000
			p.Name = fmt.Sprintf("r%g/%s", rate, c)
			switch c {
			case "off":
				p.Rules = Rules{CertLock: true, LateGuard: true, Carry: true}
			case "benign":
				p.SwEvery, p.MigRate = 20, 1
			}
			ps = append(ps, p)
		}
	}
	return faults(f, ps)
}

func compromised() []Params {
	var ps []Params
	for _, c := range []struct {
		name, attack string
		rho          int
	}{{"idle", "", 0}, {"switch", "storm-switch", 0}, {"migrate", "storm-migrate", 0}, {"redraw-rho0", "redraw", 0},
		{"redraw-rho1", "redraw", 1}, {"redraw-rho3", "redraw", 3}, {"all-rho1", "storm-all", 1}} {
		p := base()
		p.Name, p.Attack, p.Rho = c.name, c.attack, c.rho
		p.Accts, p.StateMB, p.EpochH, p.Dur = 10000, 100, 100, 120
		ps = append(ps, p)
	}
	return faults(0.10, ps)
}

func priceR2() []Params {
	var ps []Params
	for _, every := range []float64{5, 20} {
		for _, c := range []string{"flat-none", "flat-stop", "flat-now", "ep-none", "ep-stop", "ep-epoch"} {
			p := base()
			p.Name, p.Accts, p.StateMB, p.SwEvery, p.Dur = fmt.Sprintf("e%g/%s", every, c), 10000, 100, every, 120
			if c[:2] == "ep" {
				p.EpochH = 60
			}
			switch c {
			case "flat-none", "ep-none":
				p.SwEvery = 0
			case "flat-now":
				p.Rules.R2 = false
			case "ep-epoch":
				p.SwEpoch = true
			}
			ps = append(ps, p)
		}
	}
	return faults(0.10, ps)
}

func priceR4() []Params {
	var ps []Params
	for _, mb := range []float64{100, 1000} {
		for _, d := range []int{0, 1, 3} {
			p := base()
			p.Name = fmt.Sprintf("s%g/draws%d", mb, d)
			p.Accts, p.StateMB, p.Redraws, p.Rho, p.Dur = 10000, mb, d, 3, 160
			ps = append(ps, p)
		}
	}
	return faults(0.10, ps)
}

func priceR5() []Params {
	var ps []Params
	for _, r := range []float64{0, 1, 2, 5} {
		for _, c := range []string{"freeze", "instant"} {
			if r == 0 && c == "instant" {
				continue
			}
			p := base()
			p.Name, p.MigRate, p.Accts = fmt.Sprintf("m%g/%s", r, c), r, 10000
			p.Rules.R5, p.Hot = c == "freeze", 2
			ps = append(ps, p)
		}
	}
	return faults(0.10, ps)
}

func live() []Params {
	var out []Params
	for _, p := range append(compromised(), priceR2()...) {
		if p.Name == "all-rho1/F0.1" || p.Name == "switch/F0.1" || p.Name == "migrate/F0.1" || p.Name == "e5/ep-stop/F0.1" {
			p.Drain = 900
			out = append(out, p)
		}
	}
	return out
}

func main() {
	exp := flag.String("exp", "gate16", "gate16, gate64, over4, over16, comp4, r2, r4, r5, live; post hoc: controls, scope16, scope64, load, xto, learn, proto, drain; revision: cost4, cost16, sustain, compose, composeatk, proto2, draws")
	seeds := flag.Int("seeds", 3, "number of seeds")
	first := flag.Int("first", 1, "first seed")
	flag.IntVar(&measW, "measw", 5, "number of measured turns")
	flag.Float64Var(&measF, "measf", 1.25, "factor of the measured initial timeouts")
	resume := flag.Bool("resume", false, "skip the runs that the output file already holds")
	workers := flag.Int("workers", runtime.NumCPU(), "parallel runs")
	dur := flag.Float64("dur", 0, "override of the simulated duration")
	guardN := flag.Int("guard", 2, "rule R7: failed rounds per epoch before the fallback (experiments guard and guardgate)")
	drain := flag.Float64("drain", 0, "override of the time after the last arrival")
	pick := flag.String("pick", "", "file with lines \"configuration seed\": run only these")
	timers := flag.String("timers", "", "views per doubling of the timeout: x4 for the commit protocol, v4 for PBFT, xv4 for both")
	firstX := flag.Float64("xto", 0, "override of the first timeout of the commit protocol")
	only := flag.String("only", "", "run only the configuration with this name")
	out := flag.String("out", "", "JSONL output (default stdout)")
	tvUs := flag.Float64("tv", 0, "microseconds per Ed25519 verification (0 = measure on this machine)")
	svNs := flag.Float64("sv", 0, "nanoseconds per operation for the shield (0 = measure on this machine)")
	measure := flag.Bool("measure", false, "print the verification cost (us) and the shield cost per operation (ns) and exit")
	flag.Parse()
	switch *exp {
	case "train":
		trainMain()
		return
	case "quick":
		quickMain()
		return
	}
	if *exp == "draws" {
		drawTest(*seeds)
		return
	}
	if *measure {
		fmt.Printf("%.1f %.1f\n", verifyCost()*1e6, shieldCost()*1e9)
		return
	}
	var ps []Params
	switch *exp {
	case "gate16":
		ps = gate(16)
	case "gate64":
		ps = gate(64)
	case "over4":
		ps = overhead(4, 0.10, []float64{60, 200})
	case "over16":
		ps = overhead(16, 0.07, []float64{60})
	case "comp4":
		ps = compromised()
	case "r2":
		ps = priceR2()
	case "r4":
		ps = priceR4()
	case "r5":
		ps = priceR5()
	case "live":
		ps = live()
	case "controls":
		ps = controls()
	case "scope16":
		ps = scopes(16)
	case "scope64":
		ps = scopes(64)
	case "load":
		ps = load()
	case "drain":
		ps = drained()
	case "proto":
		ps = protoTwin()
	case "learn":
		ps = learned()
	case "xto":
		ps = xto()
	case "cost4":
		ps = cost(4, 0.10, []float64{60, 200, 400})
	case "cost16":
		ps = cost(16, 0.07, []float64{60})
	case "sustain":
		ps = sustain()
	case "proto2":
		ps = protoTwin2()
	case "compose":
		ps = compose()
	case "mig":
		ps = migration()
	case "guard":
		ps = guarded(*guardN)
	case "onset":
		ps = onset(*guardN)
	case "r7price":
		ps = priceR7(*guardN)
	case "guardgate16":
		ps = guardGate(16, *guardN)
	case "guardgate64":
		ps = guardGate(64, *guardN)
	case "rotabenign":
		ps = rotaMain(*guardN, false)
	case "rotahostile":
		ps = rotaMain(*guardN, true)
	case "rotaonset":
		ps = rotaOnset(*guardN)
	case "rotaprice":
		ps = rotaPrice(*guardN)
	case "rotaslow":
		ps = rotaSlow(*guardN)
	case "measslow":
		ps = measSlow(*guardN)
	case "measstep":
		ps = measStep(*guardN)
	case "measlate":
		ps = measLate(*guardN)
	case "meashostile":
		ps = measHostile(*guardN)
	case "measrest":
		ps = measRest(*guardN)
	case "measgate16":
		ps = measGate(16, *guardN)
	case "measgate64":
		ps = measGate(64, *guardN)
	case "plmain", "plhigh":
		ps = plMain(*guardN, *first)
	case "plfix":
		ps = plFix(*guardN, *first)
	case "lockgate":
		ps = lockGate(*guardN)
	case "plscale":
		ps = plScale(*guardN, *first)
	case "plsustain":
		ps = plSustain(*guardN, *first, sustainRates)
	case "capslow":
		ps = capSlow(*guardN)
	case "capload":
		ps = capLoad(*guardN)
	case "caphostile":
		ps = capHostile(*guardN)
	case "caplate":
		ps = capLate(*guardN)
	case "capnormal":
		ps = capNormal(*guardN)
	case "capgate16":
		ps = capGate(16, *guardN)
	case "capgate64":
		ps = capGate(64, *guardN)
	case "rotagate16":
		ps = rotaGate(16, *guardN)
	case "rotagate64":
		ps = rotaGate(64, *guardN)
	case "composeatk":
		ps = composeAttack()
	default:
		fmt.Fprintln(os.Stderr, "unknown experiment")
		os.Exit(2)
	}
	for i := range ps {
		if *firstX > 0 {
			ps[i].XTimeout = *firstX
		}
	}
	if *timers != "" {
		for i := range ps {
			c, err := strconv.Atoi(strings.TrimLeft(*timers, "xv"))
			if err != nil {
				panic(err)
			}
			if strings.Contains(*timers, "x") {
				ps[i].XPer = c
			}
			if strings.Contains(*timers, "v") {
				ps[i].VPer = c
			}
			ps[i].Name += "/" + *timers
		}
	}
	tv := *tvUs / 1e6
	if tv <= 0 {
		tv = verifyCost()
	}
	sv := *svNs / 1e9
	if sv <= 0 {
		sv = shieldCost()
	}
	have := map[string]bool{}
	if *resume && *out != "" {
		if f, err := os.Open(*out); err == nil {
			d := json.NewDecoder(f)
			for {
				var o struct {
					Params Params `json:"params"`
				}
				if d.Decode(&o) != nil {
					break
				}
				have[fmt.Sprint(o.Params.Name, " ", o.Params.Seed)] = true
			}
			f.Close()
			fmt.Fprintln(os.Stderr, "resume:", len(have), "runs are there already")
		}
	}
	picked := map[string]bool{}
	if *pick != "" {
		b, err := os.ReadFile(*pick)
		if err != nil {
			panic(err)
		}
		for _, l := range strings.Split(strings.TrimSpace(string(b)), "\n") {
			picked[l] = true
		}
	}
	w := os.Stdout
	if *out != "" {
		f, err := os.OpenFile(*out, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			panic(err)
		}
		defer f.Close()
		w = f
	}
	jobs := make(chan Params)
	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := 0; i < *workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				t0 := time.Now()
				s := NewSim(p, tv, sv)
				r := s.Run()
				span := p.Dur - 10
				o := map[string]interface{}{"exp": *exp, "params": p, "S1": r.S1, "S2": r.S2, "S3neg": r.S3Neg, "S3diff": r.S3Diff, "unbacked": r.Unbacked,
					"conserve": r.Conserve, "first_violation_s": r.FirstViol, "stuck": r.Stuck, "undecided": r.Undecided, "rejected": r.Rejected, "miss": r.Miss, "open_at_draw": r.OpenAtDraw,
					"offered": r.Offered, "local_ok": r.LocalOK, "local_no": r.LocalNo, "expired": r.Expired, "draws": r.Draws, "bad_draws": r.BadDraws,
					"switches": r.Switches, "sw_delay_mean": mean(r.SwDelay), "sw_delay_p95": pct(r.SwDelay, .95), "sw_done": len(r.SwDelay),
					"gap_mean": mean(r.Gap), "gap_p99": pct(r.Gap, .99), "gap_max": pct(r.Gap, 1), "boundary_mean": mean(r.Pause), "boundary_max": pct(r.Pause, 1), "outage_mean": mean(r.Outage), "outage_max": pct(r.Outage, 1),
					"mig_ok": r.MigOK, "mig_abort": r.MigAb, "mig_refused": r.MigRef, "mig_open": r.MigOpen, "ab_frozen": r.AbFrozen,
					"unavail_mean": mean(r.Unavail), "unavail_p95": pct(r.Unavail, .95), "lat_local_p95": pct(r.LatL, .95), "lat_local_mean": mean(r.LatL),
					"max_byz": r.MaxByz, "blocks": r.Blocks, "timeouts": r.VChg, "cross_commit": r.CrossC, "cross_abort": r.CrossA,
					"tps": float64(r.LocalOK+r.CrossC) / span, "lat_local_p50": pct(r.LatL, .5), "lat_cross_p50": pct(r.LatX, .5), "lat_cross_p95": pct(r.LatX, .95),
					"lock_mean": mean(r.Lock), "lock_p50": pct(r.Lock, .5), "lock_p95": pct(r.Lock, .95), "lock_p99": pct(r.Lock, .99),
					"xmsgs_per_tx": r.XMsgs / float64(r.CrossC+r.CrossA+1), "xbytes_per_tx": r.XBytes / float64(r.CrossC+r.CrossA+1),
					"offered_cross": r.OffX, "pend_cross": r.PendX, "pend_local": r.PendL, "local_in30": r.LocalIn30, "cross_in30": r.CrossIn30,
					"open_dst": r.OpenDst, "one_sided": r.OneSided, "sw_asked": r.SwAsked, "sw_due": r.SwDue, "sw_in30": r.SwIn30, "resubmitted": r.Again, "mig_asked": r.MigAsked, "holds": r.Holds, "falls": r.Falls, "fall_at": r.FallAt,
					"cpu_util": r.Busy / r.HonestSec, "shield_util": r.ShieldBusy / r.HonestSec, "lat_local_p99": pct(r.LatL, .99),
					"hot_offered": r.HotOff, "hot_cross": r.HotX, "load_share": r.LoadShare, "lat_mean": meanAll(r.LatL, r.LatX), "lat_p95": pct(append(append([]float64(nil), r.LatL...), r.LatX...), .95),
					"events": r.Events, "wall_s": time.Since(t0).Seconds(), "verify_us": tv * 1e6, "shield_ns": sv * 1e9}
				b, _ := json.Marshal(o)
				mu.Lock()
				fmt.Fprintln(w, string(b))
				mu.Unlock()
			}
		}()
	}
	for sd := *first; sd < *first+*seeds; sd++ {
		for _, p := range ps {
			if *only != "" && p.Name != *only {
				continue
			}
			p.Seed = uint64(sd)
			p = withNet(p)
			if k := fmt.Sprint(p.Name, " ", p.Seed); have[k] || *pick != "" && !picked[k] {
				continue
			}
			if *dur > 0 {
				p.Dur = *dur
			}
			if *drain > 0 {
				p.Drain = *drain
			}
			jobs <- p
		}
	}
	close(jobs)
	wg.Wait()
}
