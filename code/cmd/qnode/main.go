package main

import (
	"bufio"
	"crypto/ed25519"
	"encoding/gob"
	"encoding/json"
	"flag"
	"fmt"
	"math/rand"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"time"
)

func pct(a []float64, p float64) float64 {
	if len(a) == 0 {
		return -1
	}
	sort.Float64s(a)
	return a[int(p*float64(len(a)-1))]
}

func main() {
	node := flag.Int("node", -1, "internal: run validator with this number")
	cfg := flag.String("cfg", "", "internal: configuration file")
	name := flag.String("name", "run", "name of the configuration")
	k := flag.Int("k", 2, "shards")
	nn := flag.Int("n", 4, "validators per shard")
	F := flag.Float64("F", 0, "fraction of Byzantine validators, drawn over all shards")
	byz := flag.String("byz", "silent", "silent; push (propose forbidden commands); defy (switch to Jolteon, lose its turns there and leave out the switch back)")
	shield := flag.String("shield", "full", "full, filter (proposers only), none")
	proto := flag.Int("proto", 0, "0 PBFT, 1 Jolteon")
	rate := flag.Float64("rate", 30, "transactions per second and shard")
	cross := flag.Float64("cross", 0.1, "fraction of cross-shard transactions")
	sw := flag.Float64("sw", 0, "seconds between switches of a shard")
	weak := flag.Bool("weak", false, "the controller also asks for a protocol outside the suite")
	mig := flag.Float64("mig", 0, "migrations per second")
	hotmig := flag.Bool("hotmig", false, "migrate the account that was debited last")
	dur := flag.Float64("dur", 30, "seconds of load")
	drain := flag.Float64("drain", 15, "seconds after the last arrival")
	seed := flag.Int64("seed", 1, "seed of the workload and of the draw")
	base := flag.Int("base", 21000, "first TCP port")
	accts := flag.Int("accts", 2000, "accounts per shard")
	r7 := flag.String("r7", "off", "off; fixed (rule R7 and rotation timeouts); all (with measured delays)")
	epoch := flag.Int("epoch", 60, "heights that R7 counts as an epoch")
	slow := flag.Float64("slow", 1, "factor on all message delays and on the commit timeout")
	lag := flag.Float64("lag", 0, "extra delay in seconds of all consensus messages to one honest validator per shard")
	out := flag.String("out", "", "JSONL output")
	flag.Parse()
	if flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "unexpected arguments:", flag.Args())
		os.Exit(2)
	}
	if *node >= 0 {
		b, err := os.ReadFile(*cfg)
		if err != nil {
			panic(err)
		}
		c := new(Cfg)
		if err := json.Unmarshal(b, c); err != nil {
			panic(err)
		}
		runNode(*node, c)
		return
	}
	r := rand.New(rand.NewSource(*seed))
	tot := *k * *nn
	dir, err := os.MkdirTemp("", "qnode")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)
	c := &Cfg{K: *k, N: *nn, Base: *base, Accts: *accts, Proto: *proto, Batch: 400, Shield: *shield, ByzMode: *byz, MeanMs: 100 * *slow, SdMs: 50 * *slow, Tick: 0.2, Timeout: 2.5, XTimeout: 4 * *slow,
		R7: *r7 != "off", Rota: *r7 != "off", Meas: *r7 == "all", Epoch: *epoch, Lag: *lag, Late: make([]bool, tot),
		Dir: dir, Dur: *dur, Drain: *drain, Byz: make([]bool, tot), Shard: make([]int, tot), Mem: make([][]int, *k)}
	for i := 0; i < int(*F*float64(tot)); i++ {
		c.Byz[i] = true
	}
	maxByz := 0
	for i, id := range r.Perm(tot) {
		c.Shard[id] = i / *nn
		c.Mem[i / *nn] = append(c.Mem[i / *nn], id)
	}
	for _, m := range c.Mem {
		b := 0
		for _, id := range m {
			if c.Byz[id] {
				b++
			}
		}
		maxByz = max(maxByz, b)
	}
	for _, m := range c.Mem {
		for _, id := range m {
			if *lag > 0 && !c.Byz[id] {
				c.Late[id] = true
				break
			}
		}
	}
	cf := filepath.Join(dir, "cfg.json")
	j, _ := json.Marshal(c)
	os.WriteFile(cf, j, 0o644)
	exe, _ := os.Executable()
	procs := make([]*exec.Cmd, tot)
	ready := make(chan bool, tot)
	for i := range procs {
		p := exec.Command(exe, "-node", fmt.Sprint(i), "-cfg", cf)
		p.Env = append(os.Environ(), "GOMAXPROCS=2")
		p.Stderr = os.Stderr
		o, _ := p.StdoutPipe()
		if err := p.Start(); err != nil {
			panic(err)
		}
		procs[i] = p
		go func() { bufio.NewReader(o).ReadString('\n'); ready <- true }()
	}
	defer func() {
		for _, p := range procs {
			p.Process.Kill()
			p.Wait()
		}
	}()
	for range procs {
		<-ready
	}
	conns := make([]*gob.Encoder, tot)
	var raw []net.Conn
	for i := range conns {
		w := dial(*base + i)
		raw = append(raw, w)
		conns[i] = gob.NewEncoder(w)
	}
	send := func(sh int, m *Msg) {
		for _, id := range c.Mem[sh] {
			conns[id].Encode(m)
		}
	}
	t0 := time.Now().Add(500 * time.Millisecond)
	for sh := range c.Mem {
		send(sh, &Msg{F: F2(cStart), At: t0.UnixNano()})
	}

	sk := key(tot)
	type evt struct {
		t  float64
		do func()
	}
	var evs []evt
	arr := map[uint64]int64{}
	crossed := map[uint64]bool{}
	home := make([]int, *k**accts)
	for i := range home {
		home[i] = i / *accts
	}
	id := uint64(0)
	lastSrc := make([]int32, *k)
	acct := func(sh int) int32 {
		if r.Float64() < 0.2 {
			return int32(sh**accts + r.Intn(*accts/100+1))
		}
		return int32(sh**accts + r.Intn(*accts))
	}
	issue := func(t *Tx) {
		t.T0 = time.Now().UnixNano()
		t.Sig = ed25519.Sign(sk, t.dig())
		arr[t.ID] = t.T0
		send(int(t.Src), &Msg{F: F2(cTx), T: t})
		if t.Dst != t.Src {
			send(int(t.Dst), &Msg{F: F2(cTx), T: t})
		}
	}
	for sh := 0; sh < *k; sh++ {
		sh := sh
		for t := r.ExpFloat64() / *rate; t < *dur; t += r.ExpFloat64() / *rate {
			d := sh
			if *k > 1 && r.Float64() < *cross {
				d = (sh + 1 + r.Intn(*k-1)) % *k
			}
			id++
			x := &Tx{ID: id, From: acct(sh), To: acct(d), Amt: int64(1 + r.Intn(20)), Src: int16(sh), Dst: int16(d)}
			crossed[id] = d != sh
			evs = append(evs, evt{t, func() {
				if x.Src != x.Dst {
					lastSrc[x.Src] = x.From
				}
				issue(x)
			}})
		}
		if *sw > 0 {
			p, n := *proto, 0
			for t := 5 + r.Float64()**sw; t < *dur; t += *sw {
				p = 1 - p
				n++
				q := p
				if *weak && n%2 == 1 {
					q, p = pWeak, 1-p
				}
				cm := &Cmd{On: true, P: q, ID: n}
				evs = append(evs, evt{t, func() { cm.T0 = time.Now().UnixNano(); send(sh, &Msg{F: F2(cCmd), C: cm}) }})
			}
		}
	}
	if *mig > 0 && *k > 1 {
		for t := 5 + r.ExpFloat64() / *mig; t < *dur; t += r.ExpFloat64() / *mig {
			id++
			sh := r.Intn(*k)
			x := &Tx{ID: id, Mig: true, From: int32(sh**accts + r.Intn(*accts/100+1)), Src: int16(sh), Dst: int16((sh + 1 + r.Intn(*k-1)) % *k)}
			evs = append(evs, evt{t, func() {
				if *hotmig && lastSrc[x.Src] != 0 {
					x.From = lastSrc[x.Src]
				}
				x.To = x.From
				issue(x)
			}})
		}
	}
	sort.SliceStable(evs, func(a, b int) bool { return evs[a].t < evs[b].t })
	for _, e := range evs {
		time.Sleep(time.Until(t0.Add(time.Duration(e.t * 1e9))))
		e.do()
	}
	time.Sleep(time.Until(t0.Add(time.Duration((*dur + *drain) * 1e9))))
	for sh := range c.Mem {
		send(sh, &Msg{F: F2(cStop)})
	}
	logs := make([]*Log, tot)
	for i := range logs {
		p := filepath.Join(dir, fmt.Sprintf("node%d.json", i))
		for w := 0; w < 200; w++ {
			if b, err := os.ReadFile(p); err == nil {
				logs[i] = new(Log)
				json.Unmarshal(b, logs[i])
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	res := analyse(c, logs, arr, crossed, *dur, t0.UnixNano())
	res["name"], res["seed"], res["k"], res["n"], res["F"], res["shield"], res["proto"], res["rate"], res["sw_every"], res["mig"], res["byz"], res["max_byz"] =
		*name, *seed, *k, *nn, *F, *shield, *proto, *rate, *sw, *mig, *byz, maxByz
	res["dur"], res["cross"], res["r7"], res["slow"], res["lag"], res["epoch"] = *dur, *cross, *r7, *slow, *lag, *epoch
	b, _ := json.Marshal(res)
	if *out != "" {
		f, _ := os.OpenFile(*out, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		fmt.Fprintln(f, string(b))
		f.Close()
	} else {
		fmt.Println(string(b))
	}
	for _, w := range raw {
		w.Close()
	}
}

const warm = 10

func F2(k uint8) F { return F{K: k} }

func analyse(c *Cfg, logs []*Log, arr map[uint64]int64, crossed map[uint64]bool, dur float64, t0 int64) map[string]interface{} {
	s1, bad, missing, fatal := 0, 0, 0, ""
	total, resid := int64(0), map[int32]int{}
	fin := make([]map[uint64][]float64, c.K)
	com := make([]map[uint64]bool, c.K)
	swT := map[[2]int][]float64{}
	var blocks, rej, ref, ops int
	var cpu, shieldNs, shieldN, execNs, execOps, msgs, ver, held, frozen, refs float64
	minH := 1 << 30
	var bests []*Log
	split, broken, falls, holdBlk := 0, 0, 0, 0
	var mus []float64
	fallAt := make([][]float64, c.K)
	for sh := 0; sh < c.K; sh++ {
		at := map[int32]string{}
		led := map[int32]Led{}
		fin[sh], com[sh] = map[uint64][]float64{}, map[uint64]bool{}
		var best *Log
		for _, id := range c.Mem[sh] {
			l := logs[id]
			if l == nil {
				missing++
				continue
			}
			cpu += l.CPU
			if c.Byz[id] {
				continue
			}
			if l.Fatal != "" {
				fatal = l.Fatal
			}
			for _, b := range l.Blocks {
				if h, ok := at[b.H]; ok && h != b.Hash {
					s1++
				}
				at[b.H] = b.Hash
				if x, ok := led[b.H]; ok && x != b.Led {
					split++
				}
				led[b.H] = b.Led
			}
			for _, x := range l.Fin {
				fin[sh][x.ID] = append(fin[sh][x.ID], float64(x.T))
			}
			for _, x := range l.Commit {
				com[sh][x] = true
			}
			for _, x := range l.Switch {
				swT[[2]int{sh, x.ID}] = append(swT[[2]int{sh, x.ID}], float64(x.T-x.T0)/1e9)
			}
			if len(l.Falls) > 0 {
				fallAt[sh] = append(fallAt[sh], float64(l.Falls[0]-t0)/1e9)
			}
			minH = min(minH, len(l.Blocks))
			rej += l.Rejected
			shieldNs += float64(l.ShieldNs)
			shieldN += float64(l.ShieldN)
			execNs += float64(l.ExecNs)
			execOps += float64(l.ExecOps)
			msgs += float64(l.Msgs)
			ver += float64(l.Verifies)
			ref += l.Refused
			if best == nil || len(l.Blocks) > len(best.Blocks) {
				best = l
			}
		}
		if best == nil {
			continue
		}
		bests = append(bests, best)
		blocks += len(best.Blocks)
		falls += len(best.Falls)
		for _, b := range best.Blocks {
			if w := (b.H - 1) / int32(c.Epoch); c.R7 && b.Led.Until > w {
				holdBlk++
				if b.To == pJolt || (b.P == pJolt && b.To != pPBFT) {
					broken++
				}
			}
			mus = append(mus, float64(b.Led.Mu)/1e3)
		}
		for _, b := range best.Blocks {
			ops += b.Ops
		}
		bad += best.Bad
		held += float64(best.Held)
		frozen += float64(best.Frozen)
		refs += float64(best.OpenRefs)
		for a, b := range best.Bal {
			total += b
			resid[a]++
		}
	}

	open, diff, transit := 0, 0, 0
	inst := map[uint64]bool{}
	type out struct{ n, commit, c, a int }
	outc := map[uint64]*out{}
	for _, l := range bests {
		for _, id := range l.Installed {
			inst[id] = true
		}
		for id, v := range l.Votes {
			o := outc[id]
			if o == nil {
				o = new(out)
				outc[id] = o
			}
			if v&3 == dCommit {
				o.commit++
			}
			switch v >> 2 {
			case dCommit:
				o.c++
			case dAbort:
				o.a++
			}
		}
	}
	for id, o := range outc {
		if o.c > 0 && o.a > 0 {
			diff++
		}
		if o.commit > 0 && o.c+o.a < 2 {
			open++
		}
		if _, tx := crossed[id]; !tx && o.c > 0 && !inst[id] {
			transit++
		}
	}
	dup, oneSided := 0, 0
	for _, x := range resid {
		if x > 1 {
			dup++
		}
	}
	f1 := (c.N-1)/3 + 1
	done := func(sh int, id uint64) float64 {
		a := fin[sh][id]
		if len(a) < f1 {
			return -1
		}
		sort.Float64s(a)
		return a[f1-1]
	}
	var ll, lx []float64
	inWin := func(id uint64) bool { return float64(arr[id]-t0)/1e9 >= warm }
	offered, offX, lin, xin := 0, 0, 0, 0
	for id := range arr {
		if _, isTx := crossed[id]; isTx && inWin(id) {
			offered++
			if crossed[id] {
				offX++
			}
		}
		n, last := 0, 0.0
		for sh := 0; sh < c.K; sh++ {
			if t := done(sh, id); t > 0 {
				n++
				last = max(last, t)
			}
		}
		if _, isTx := crossed[id]; !isTx {
			continue
		}
		if crossed[id] && n == 1 {
			oneSided++
		}
		if !inWin(id) {
			continue
		}
		if !crossed[id] && n == 1 {
			ll = append(ll, (last-float64(arr[id]))/1e9)
			if ll[len(ll)-1] <= 30 {
				lin++
			}
		}
		if crossed[id] && n == 2 {
			lx = append(lx, (last-float64(arr[id]))/1e9)
			if lx[len(lx)-1] <= 30 {
				xin++
			}
		}
	}
	mean := func(a []float64) float64 {
		if len(a) == 0 {
			return -1
		}
		t := 0.0
		for _, x := range a {
			t += x
		}
		return t / float64(len(a))
	}
	var sd []float64
	for _, a := range swT {
		if q := 2*c.N/3 + 1; len(a) >= q {
			sort.Float64s(a)
			sd = append(sd, a[q-1])
		}
	}
	var back []float64
	for _, a := range fallAt {
		if q := 2*c.N/3 + 1; len(a) >= q {
			sort.Float64s(a)
			back = append(back, a[q-1])
		}
	}
	return map[string]interface{}{"r7_split": split, "r7_broken": broken, "falls": falls, "hold_blocks": holdBlk, "first_fall_mean": mean(back), "mu_ms_p50": pct(mus, .5), "offered_cross": offX, "local_in30": lin, "cross_in30": xin,
		"S1": s1, "S3_exec": bad, "dup_resident": dup, "one_sided": oneSided, "conserved": total == int64(c.K*c.Accts)*1000, "total": total,
		"fatal": fatal, "missing_logs": missing, "blocks": blocks, "min_blocks": minH, "ops": ops, "offered": offered, "local_ok": len(ll), "cross_ok": len(lx),
		"tps": float64(len(ll)+len(lx)) / (dur - warm), "lat_local_mean": mean(ll), "lat_local_p50": pct(ll, .5), "lat_local_p95": pct(ll, .95), "lat_cross_p50": pct(lx, .5), "lat_cross_p95": pct(lx, .95),
		"sw_done": len(sd), "sw_delay_mean": mean(sd), "rejected": rej, "refused": ref, "cpu_s": cpu, "msgs": msgs, "verifies": ver,
		"shield_us": shieldNs / max(1, shieldN) / 1e3, "shield_checks": shieldN, "exec_us_per_block": execNs / 1e3 / max(1, float64(blocks*c.N)), "exec_us_per_op": execNs / 1e3 / max(1, execOps),
		"held_end": held, "frozen_end": frozen, "refs_end": refs, "open_end": open, "diff_decision": diff, "transit_end": transit, "procs": c.K * c.N}
}
