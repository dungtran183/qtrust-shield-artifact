package main

import (
	"flag"
	"fmt"
	"hash/maphash"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
)

const (
	None   = 0
	Commit = 1
	Abort  = 2
)
const MaxH = 10

type Loc struct {
	View  uint8
	Prep  uint8
	Com   uint8
	LockV uint8
	LockD uint8
}

type State struct {
	H     [MaxH]Loc
	PrepN [5][3]uint8
	ComN  [5][3]uint8
	VC    [5][9]uint8
	VoteI uint8
	VoteJ uint8
	Resv  uint8
	Bal   int8
	AppI  uint8
	AppJ  uint8
	TO    uint8
	Spent uint8
}

type Cfg struct {
	h, f, q, views int
	carry          bool
	lateGuard      bool
	lock           string
	needVotes      bool
}

func lockIdx(v, d uint8) int {
	if d == None {
		return 0
	}
	return int(v-1)*2 + int(d)
}

func (c *Cfg) pc(s *State, v, d uint8) bool  { return int(s.PrepN[v][d])+c.f >= c.q }
func (c *Cfg) dcv(s *State, v, d uint8) bool { return int(s.ComN[v][d])+c.f >= c.q }
func (c *Cfg) dc(s *State, d uint8) bool {
	for v := 1; v <= c.views; v++ {

		if c.pc(s, uint8(v), d) && c.dcv(s, uint8(v), d) && s.ComN[v][d] > 0 {
			return true
		}
	}
	return false
}

func (c *Cfg) baseOK(s *State, v, d uint8) bool {
	if d == Commit {
		return !c.needVotes || (s.VoteI == Commit && s.VoteJ == Commit)
	}
	return v > 1 || s.VoteI == Abort || s.VoteJ == Abort
}

func (c *Cfg) justified(s *State, v, d uint8) bool {
	if v == 1 {
		return c.baseOK(s, v, d)
	}
	if !c.carry {
		n := 0
		for _, x := range s.VC[v] {
			n += int(x)
		}
		return n+c.f >= c.q && c.baseOK(s, v, d)
	}
	need := c.q - c.f

	cnt := int(s.VC[v][0])
	if cnt >= need && c.baseOK(s, v, d) {
		return true
	}
	for lv := uint8(1); lv < v; lv++ {
		a, b := int(s.VC[v][lockIdx(lv, Commit)]), int(s.VC[v][lockIdx(lv, Abort)])
		x, y := a, b
		if d == Abort {
			x, y = b, a
		}
		_ = y

		if (x > 0 || c.pc(s, lv, d)) && cnt+x >= need {
			return true
		}
		cnt += a + b

	}
	return false
}

func (c *Cfg) canon(s *State) {
	h := s.H[:c.h]
	sort.Slice(h, func(i, j int) bool { return key(h[i]) < key(h[j]) })
}
func key(l Loc) uint32 {
	return uint32(l.View)<<16 | uint32(l.Prep)<<12 | uint32(l.Com)<<8 | uint32(l.LockV)<<4 | uint32(l.LockD)
}

func (c *Cfg) applyI(s *State, d uint8) bool {
	if s.AppI != None {
		return false
	}
	s.AppI = d
	if s.Resv == 1 {
		if d == Commit {
			s.Resv = 2
			s.Bal--
		} else {
			s.Resv = 3
		}
	} else if d == Commit {
		s.Bal--
	}
	return true
}

func (c *Cfg) next(s *State, out func(State, string)) {
	try := func(t State, n string) { c.canon(&t); out(t, n) }

	if s.VoteI == None {
		if !(c.lateGuard && s.AppI != None) {
			if s.Bal >= 1 && s.Spent == 0 {
				t := *s
				t.VoteI, t.Resv = Commit, 1
				try(t, "I reserves and votes commit")
			}
			t := *s
			t.VoteI = Abort
			try(t, "I votes abort")
		}
	}
	if s.VoteJ == None && !(c.lateGuard && s.AppJ != None) {
		for _, d := range []uint8{Commit, Abort} {
			t := *s
			t.VoteJ = d
			try(t, fmt.Sprintf("J votes %d", d))
		}
	}

	for i := 0; i < c.h; i++ {
		if i > 0 && s.H[i] == s.H[i-1] {
			continue
		}
		l := s.H[i]
		v := l.View
		if l.Prep == None {
			for _, d := range []uint8{Commit, Abort} {
				if c.justified(s, v, d) {
					t := *s
					t.H[i].Prep = d
					t.PrepN[v][d]++
					try(t, fmt.Sprintf("prepare v%d d%d", v, d))
				}
			}
		}
		if l.Com == None {
			for _, d := range []uint8{Commit, Abort} {
				if c.pc(s, v, d) && s.PrepN[v][d] > 0 {
					t := *s
					t.H[i].Com, t.H[i].LockV, t.H[i].LockD = d, v, d
					t.ComN[v][d]++
					try(t, fmt.Sprintf("commit-sign v%d d%d", v, d))
				}
			}
		}
		if int(v) < c.views {
			t := *s
			t.H[i].View++
			t.H[i].Prep, t.H[i].Com = None, None
			t.VC[v+1][lockIdx(l.LockV, l.LockD)]++
			try(t, fmt.Sprintf("timeout, enter v%d", v+1))
		}
	}

	for _, d := range []uint8{Commit, Abort} {
		if c.dc(s, d) {
			t := *s
			if c.applyI(&t, d) {
				try(t, fmt.Sprintf("I applies %d", d))
			}
			if s.AppJ == None {
				t := *s
				t.AppJ = d
				try(t, fmt.Sprintf("J applies %d", d))
			}
		}
	}

	if s.Spent == 0 && s.Resv != 1 && s.Bal >= 1 {
		t := *s
		t.Spent = 1
		t.Bal--
		try(t, "local spend")
	}
	if c.lock == "timeout" && s.Resv == 1 && s.AppI == None && s.TO == 0 {
		t := *s
		t.TO, t.Resv = 1, 3
		try(t, "I releases the lock on a local timeout")
	}
}

func (c *Cfg) bad(s *State) string {
	if c.dc(s, Commit) && c.dc(s, Abort) {
		return "S2: two decisions"
	}
	if s.Bal < 0 {
		return "S3: negative balance"
	}
	if s.AppI != None && s.AppJ != None && s.AppI != s.AppJ {
		return "S3: shards apply different decisions"
	}
	if s.AppI != None && s.Resv == 1 {
		return "L: reservation can never be released"
	}
	return ""
}

func run(name string, c Cfg, expect bool, maxStates int, trace bool) bool {
	t0 := time.Now()
	init := State{Bal: 1}
	for i := 0; i < c.h; i++ {
		init.H[i].View = 1
	}
	seen := map[State]struct{}{init: {}}
	type edge struct {
		p State
		a string
	}
	par := map[State]edge{}
	cur := []State{init}
	depth, viol := 0, ""
	var vs State
	full := true
loop:
	for len(cur) > 0 {
		var nx []State
		for k := range cur {
			s := cur[k]
			c.next(&s, func(t State, a string) {
				if viol != "" {
					return
				}
				if _, ok := seen[t]; ok {
					return
				}
				seen[t] = struct{}{}
				if trace {
					par[t] = edge{s, a}
				}
				if b := c.bad(&t); b != "" {
					viol, vs = b, t
					return
				}
				nx = append(nx, t)
			})
			if viol != "" {
				break loop
			}
			if len(seen) > maxStates {
				full = false
				break loop
			}
		}
		cur = nx
		depth++
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	ok := (viol != "") == expect && (full || viol != "")
	fmt.Printf("{\"model\":%q,\"honest\":%d,\"byz\":%d,\"q\":%d,\"views\":%d,\"states\":%d,\"depth\":%d,\"complete\":%v,\"violation\":%q,\"expected_violation\":%v,\"as_expected\":%v,\"sec\":%.1f,\"heap_mb\":%d}\n",
		name, c.h, c.f, c.q, c.views, len(seen), depth, full && viol == "", viol, expect, ok, time.Since(t0).Seconds(), m.HeapAlloc>>20)
	if viol != "" && trace {
		var tr []string
		for s := vs; s != init; {
			e := par[s]
			tr = append(tr, e.a)
			s = e.p
		}
		for i := len(tr) - 1; i >= 0; i-- {
			fmt.Fprintf(os.Stderr, "  %s: %2d. %s\n", name, len(tr)-i, tr[i])
		}
	}
	return ok
}

func hash128(s *State) [2]uint64 {
	b := (*[unsafe.Sizeof(State{})]byte)(unsafe.Pointer(s))
	return [2]uint64{maphash.Bytes(seedA, b[:]), maphash.Bytes(seedB, b[:])}
}

var seedA, seedB = maphash.MakeSeed(), maphash.MakeSeed()

const nShard = 512

func runPar(name string, c Cfg, maxStates int64, workers int) bool {
	t0 := time.Now()
	init := State{Bal: 1}
	for i := 0; i < c.h; i++ {
		init.H[i].View = 1
	}
	var sets [nShard]map[[2]uint64]struct{}
	var mu [nShard]sync.Mutex
	for i := range sets {
		sets[i] = map[[2]uint64]struct{}{}
	}
	h0 := hash128(&init)
	sets[h0[0]%nShard][h0] = struct{}{}
	var total int64 = 1
	var viol atomic.Value
	cur := [][]State{{init}}
	depth, full := 0, true
	for {
		n := 0
		for _, x := range cur {
			n += len(x)
		}
		if n == 0 {
			break
		}
		if total > maxStates {
			full = false
			break
		}
		nx := make([][]State, workers)
		type job struct{ a, lo, hi int }
		jobs := make(chan job, 1024)
		go func() {
			for a := range cur {
				for lo := 0; lo < len(cur[a]); lo += 2048 {
					hi := lo + 2048
					if hi > len(cur[a]) {
						hi = len(cur[a])
					}
					jobs <- job{a, lo, hi}
				}
			}
			close(jobs)
		}()
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func(w int) {
				defer wg.Done()
				for j := range jobs {
					for k := j.lo; k < j.hi; k++ {
						s := cur[j.a][k]
						c.next(&s, func(t State, a string) {
							h := hash128(&t)
							i := h[0] % nShard
							mu[i].Lock()
							_, ok := sets[i][h]
							if !ok {
								sets[i][h] = struct{}{}
							}
							mu[i].Unlock()
							if ok {
								return
							}
							atomic.AddInt64(&total, 1)
							if b := c.bad(&t); b != "" {
								viol.Store(b)
							}
							nx[w] = append(nx[w], t)
						})
					}
				}
			}(w)
		}
		wg.Wait()
		cur = nx
		depth++
		if viol.Load() != nil {
			break
		}
		fmt.Fprintf(os.Stderr, "%s depth=%d states=%d %.0fs\n", name, depth, total, time.Since(t0).Seconds())
	}
	v := ""
	if x := viol.Load(); x != nil {
		v = x.(string)
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Printf("{\"model\":%q,\"honest\":%d,\"byz\":%d,\"q\":%d,\"views\":%d,\"states\":%d,\"depth\":%d,\"complete\":%v,\"violation\":%q,\"expected_violation\":false,\"as_expected\":%v,\"hash_bits\":128,\"workers\":%d,\"sec\":%.1f,\"sys_mb\":%d}\n",
		name, c.h, c.f, c.q, c.views, total, depth, full && v == "", v, full && v == "", workers, time.Since(t0).Seconds(), m.Sys>>20)
	return full && v == ""
}

func main() {
	size := flag.String("size", "4,1", "n,f of the decision committee, or 'x4' for two shards of four")
	views := flag.Int("views", 3, "views explored (at most 4)")
	max := flag.Int("max", 60000000, "state limit")
	mut := flag.String("variant", "all", "all, full, nocarry, timeout, late")
	workers := flag.Int("workers", 0, "if >0, explore the full model in parallel with hash compaction")
	flag.Parse()
	var n, f int
	fmt.Sscanf(*size, "%d,%d", &n, &f)
	q := 2*n/3 + 1
	if n-f > MaxH || *views > 4 {
		fmt.Println("size not supported")
		os.Exit(2)
	}
	base := Cfg{h: n - f, f: f, q: q, views: *views, carry: true, lateGuard: true, lock: "cert", needVotes: true}
	ok := true
	do := func(id string, c Cfg, exp bool) {
		if *mut == "all" || *mut == id {
			ok = run(fmt.Sprintf("%s n=%d", id, n), c, exp, *max, exp) && ok
		}
	}
	a := base
	a.carry = false
	do("nocarry", a, true)
	a = base
	a.lock = "timeout"
	do("timeout", a, true)
	a = base
	a.lateGuard = false
	do("late", a, true)
	if *workers > 0 && (*mut == "all" || *mut == "full") {
		ok = runPar(fmt.Sprintf("full n=%d", n), base, int64(*max), *workers) && ok
	} else {
		do("full", base, false)
	}
	if !ok {
		os.Exit(1)
	}
}
