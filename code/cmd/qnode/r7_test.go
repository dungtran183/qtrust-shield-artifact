package main

import "testing"

func TestLeaderEvidence(t *testing.T) {
	n, _ := testNode("full")
	n.c.R7, n.c.Rota, n.c.Meas, n.c.Epoch, n.c.Tick, n.c.Timeout, n.c.N = true, true, true, 60, 0.2, 2.5, 4
	n.proto = pJolt
	n.root.led = Led{Mu: 100000}
	qc := func(r int32) *Cert { return &Cert{F: F{K: kJVote, V: r}} }
	blk := func(h, r, pr int32, mu int64, c Cmd) *Block {
		return &Block{H: h, Round: r, QC: qc(pr), Mu: mu, Cmd: c}
	}
	back, away := Cmd{On: true, P: pPBFT, Auto: true}, Cmd{On: true, P: pJolt}

	if s := n.validate(blk(2, 2, 1, 100000, Cmd{}), n.root, true); s == nil || s.led.Cnt != 0 {
		t.Error("adjacent rounds are no failed turn")
	}
	if n.validate(blk(2, 3, 1, 100000, Cmd{}), n.root, true) != nil {
		t.Error("a block on hold without the switch back was accepted")
	}
	if n.validate(blk(2, 2, 1, 100000, back), n.root, true) != nil {
		t.Error("a demanded switch without evidence was accepted")
	}
	b := n.validate(blk(2, 3, 1, 100000, back), n.root, true)
	if b == nil || !b.stop || b.led.Cnt != 1 || b.led.Until != 2 {
		t.Fatalf("the switch back was refused: %+v", b)
	}
	if n.validate(blk(3, 4, 3, 100000, Cmd{}), b, true) == nil {
		t.Error("the empty child that finalizes the switch back was refused")
	}
	if c := blk(3, 4, 3, 100000, back); n.validate(c, b, true) != nil {
		t.Error("a child of a stop block that carries a command was accepted")
	}
	if s := n.validate(blk(2, 5, 1, 2000000, Cmd{}), n.root, true); s == nil || s.led.Cnt != 0 {
		t.Error("turns that were too short for the network counted")
	}

	n.proto = pPBFT
	if n.validate(&Block{H: 3, V: 1, Mu: 100000, Cmd: away}, b, false) != nil {
		t.Error("a switch away from the default protocol was accepted on hold")
	}
	s := b
	for _, h := range []int32{3, 61, 120} {
		if s = n.validate(&Block{H: h, V: 1, Mu: 100000}, s, false); s == nil {
			t.Fatal("height", h)
		}
	}
	if n.validate(&Block{H: 121, V: 1, Mu: 100000, Cmd: away}, s, false) == nil {
		t.Error("the hold did not end")
	}
}
