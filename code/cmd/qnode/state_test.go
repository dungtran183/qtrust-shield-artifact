package main

import (
	"crypto/ed25519"
	"testing"
)

func testNode(shield string) (*Node, func(t Tx) Tx) {
	c := &Cfg{K: 2, N: 4, Shield: shield, Shard: []int{0, 0, 0, 0, 1, 1, 1, 1}, Mem: [][]int{{0, 1, 2, 3}, {4, 5, 6, 7}}}
	n := &Node{c: c, seen: map[[32]byte]bool{}, root: newSt(nil)}
	for i := 0; i <= 8; i++ {
		n.pub = append(n.pub, key(i).Public().(ed25519.PublicKey))
	}
	for a := int32(0); a < 4; a++ {
		n.root.ac[a] = Acct{Bal: 100, Res: true}
	}
	return n, func(t Tx) Tx { t.Sig = ed25519.Sign(key(8), t.dig()); return t }
}

func cert(f F, who ...int) *Cert {
	c := &Cert{F: f}
	for _, i := range who {
		c.Who, c.Sig = append(c.Who, int32(i)), append(c.Sig, ed25519.Sign(key(i), f.dig()))
	}
	return c
}

func TestMigrationOfReservedAccount(t *testing.T) {
	for _, sh := range []string{"full", "none"} {
		n, sg := testNode(sh)
		v := Op{K: oVote, T: sg(Tx{ID: 1, From: 0, To: 9, Amt: 60, Src: 0, Dst: 1})}
		m := Op{K: oMig, T: sg(Tx{ID: 2, From: 0, To: 0, Src: 0, Dst: 1, Mig: true})}
		if s := n.validate(&Block{Ops: []Op{v, m}}, n.root, false); (s != nil) != (sh == "none") {
			t.Fatalf("shield %s: block accepted = %v", sh, s != nil)
		}
		if n.validate(&Block{Ops: []Op{m}}, n.root, false) == nil {
			t.Fatalf("shield %s: migration of a free account refused", sh)
		}
	}
}

func TestFrozenAccount(t *testing.T) {
	n, sg := testNode("full")
	s := n.validate(&Block{Ops: []Op{{K: oMig, T: sg(Tx{ID: 2, Src: 0, Dst: 1, Mig: true})},
		{K: oLocal, T: sg(Tx{ID: 3, From: 0, To: 1, Amt: 5})}, {K: oVote, T: sg(Tx{ID: 4, From: 0, To: 9, Amt: 5, Dst: 1})}}}, n.root, false)
	if s == nil || s.loc[3] || s.txs(4).Vote != dAbort || s.acct(0).Bal != 100 {
		t.Fatal("frozen account was used")
	}
}

func TestLateVoteAndCertificates(t *testing.T) {
	n, sg := testNode("full")
	x := sg(Tx{ID: 7, From: 0, To: 9, Amt: 5, Src: 0, Dst: 1})
	f := F{K: xCom, Sh: 0, In: 1, Tx: 7, D: dAbort, V: 1}
	ok := Op{K: oApply, T: x, DC: cert(f, 0, 1, 2, 4, 5, 6)}
	if n.qx() != 6 {
		t.Fatal("quorum", n.qx())
	}
	if n.validate(&Block{Ops: []Op{ok, {K: oVote, T: x}}}, n.root, false) != nil {
		t.Fatal("late vote accepted")
	}
	if n.validate(&Block{Ops: []Op{ok}}, n.root, false) == nil {
		t.Fatal("valid decision refused")
	}
	for _, c := range []*Cert{cert(f, 0, 1, 2, 4, 5), cert(f, 0, 0, 1, 2, 4, 5), nil} {
		if n.validate(&Block{Ops: []Op{{K: oApply, T: x, DC: c}}}, n.root, false) != nil {
			t.Fatal("invalid certificate accepted")
		}
	}
}

func TestSwitch(t *testing.T) {
	n, sg := testNode("full")
	if n.validate(&Block{Cmd: Cmd{On: true, P: pWeak}}, n.root, false) != nil {
		t.Fatal("protocol outside the suite accepted")
	}
	s := n.validate(&Block{Cmd: Cmd{On: true, P: pJolt}}, n.root, false)
	if s == nil || !s.stop {
		t.Fatal("stop block refused")
	}
	if n.validate(&Block{Ops: []Op{{K: oLocal, T: sg(Tx{ID: 1, From: 0, To: 1, Amt: 1})}}}, s, true) != nil {
		t.Fatal("operation after a stop block accepted")
	}
	if n.validate(&Block{}, s, true) == nil {
		t.Fatal("empty successor refused")
	}
}

func TestViewSynchronisation(t *testing.T) {
	n, sg := testNode("full")
	n.id, n.sk, n.ev, n.x = 0, key(0), make(chan func(), 64), map[uint64]*XI{}
	n.byz, n.c.ByzMode, n.c.XTimeout = true, "silent", 0.01
	tx := sg(Tx{ID: 9, From: 0, To: 9, Amt: 5, Src: 0, Dst: 1})
	x := n.xi(9)
	x.t = tx
	vc := func(from int, v int32) {
		m := &Msg{F: F{K: xVC, Tx: 9, V: v}, T: &tx, From: int32(from)}
		m.Sig = ed25519.Sign(key(from), m.F.dig())
		n.onX(m)
	}
	vc(4, 3)
	vc(5, 3)
	if x.v != 1 {
		t.Fatal("moved by two messages, one short of a third of eight members", x.v)
	}
	vc(6, 3)
	if x.v != 3 || !x.on {
		t.Fatal("not moved to view 3", x.v)
	}
	vc(4, 2)
	vc(5, 2)
	vc(6, 2)
	if x.v != 3 {
		t.Fatal("moved back", x.v)
	}
	(<-n.ev)()
	if x.v != 4 {
		t.Fatal("the timer of the view was not restarted", x.v)
	}
}

func TestInstallation(t *testing.T) {
	n, sg := testNode("full")
	n.sh = 1
	x := sg(Tx{ID: 5, From: 0, To: 0, Src: 0, Dst: 1, Mig: true})
	in := Op{K: oInstall, T: x, DC: cert(F{K: xRemoved, Sh: 0, Tx: 5, Amt: 100, D: dCommit}, 0, 1, 2)}
	if n.validate(&Block{Ops: []Op{in}}, n.root, false) != nil {
		t.Fatal("installed without a vote")
	}
	if s := n.validate(&Block{Ops: []Op{{K: oVote, T: x}, in}}, n.root, false); s == nil || s.acct(0).Bal != 100 {
		t.Fatal("installation refused")
	}
	if n.validate(&Block{Ops: []Op{{K: oVote, T: x}, in, in}}, n.root, false) != nil {
		t.Fatal("installed twice")
	}
}
