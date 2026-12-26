package executor

import (
	"context"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"

	"github.com/yanmad27/supcua-v2/model"
)

type fakeDriver struct {
	mu      sync.Mutex
	down    []uint16
	keys    []uint16 // DownKeys
	armed   [][]uint16
	cleared int
	batches [][]string
	probes  int
	sendErr error
	blind   bool
}

func (d *fakeDriver) Held(mask ModMask) (down []uint16) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.probes++
	for _, v := range d.down {
		if modifierFamily(v)&mask != 0 {
			down = append(down, v)
		}
	}
	return
}

func (d *fakeDriver) Physical(vk uint16) (held, known bool) { // a working hook, unless blind
	return !d.blind && slices.Contains(d.down, vk), !d.blind
}
func (d *fakeDriver) DownKeys() []uint16 { return d.keys }
func (d *fakeDriver) ArmRelease(v []uint16) {
	d.mu.Lock()
	d.armed = append(d.armed, v)
	d.mu.Unlock()
}
func (d *fakeDriver) ClearRelease() { d.mu.Lock(); d.cleared++; d.mu.Unlock() }

func (d *fakeDriver) Send(ev []RawEvent) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.batches = append(d.batches, fmtBatch(ev))
	return d.sendErr
}

func (d *fakeDriver) sent() [][]string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([][]string(nil), d.batches...)
}

func fmtBatch(ev []RawEvent) []string {
	var out []string
	for _, e := range ev {
		s := e.Key
		switch {
		case e.Mouse == MouseLeft:
			s = "mleft"
		case e.Mouse == MouseRight:
			s = "mright"
		case e.Key == "":
			s = fmt.Sprintf("%02X", e.VK)
		}
		if e.Up {
			s += "^"
		} else {
			s += "v"
		}
		out = append(out, s)
	}
	return out
}

const (
	lctrl, rctrl, lalt, lshift, lwin = 0xA2, 0xA3, 0xA4, 0xA0, 0x5B
)

func TestBuildBatch(t *testing.T) {
	a := &RawEvent{Key: "a"}
	for _, c := range []struct {
		name          string
		lift, restore []uint16
		in            *RawEvent
		tap           bool
		want          []string
	}{
		{"ctrl", []uint16{lctrl}, []uint16{lctrl}, a, false, []string{"A2^", "av", "A2v"}},
		{"both sides", []uint16{lctrl, rctrl}, []uint16{lctrl, rctrl}, a, false, []string{"A2^", "A3^", "av", "A2v", "A3v"}},
		{"shift", []uint16{lshift}, []uint16{lshift}, a, false, []string{"A0^", "av", "A0v"}},
		{"alt masked", []uint16{lalt}, []uint16{lalt}, a, false, []string{"E8v", "E8^", "A4^", "av", "A4v", "E8v", "E8^"}},
		{"win masked", []uint16{lwin}, []uint16{lwin}, a, false, []string{"E8v", "E8^", "5B^", "av", "5Bv", "E8v", "E8^"}},
		{"forced tap", []uint16{lctrl}, []uint16{lctrl}, a, true, []string{"E8v", "E8^", "A2^", "av", "A2v", "E8v", "E8^"}},
		{"lift only", []uint16{lctrl}, nil, a, false, []string{"A2^", "av"}},
		{"no input", []uint16{lctrl}, nil, nil, false, []string{"A2^"}},
	} {
		if got := fmtBatch(BuildBatch(c.lift, c.in, c.restore, c.tap)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestReleasePass(t *testing.T) {
	var p releasePass
	if p.Take(0x52) {
		t.Fatal("nothing armed")
	}
	p.Arm([]uint16{0x52, lctrl})
	if !p.Take(0x52) || p.Take(0x52) {
		t.Fatal("only the first release of an armed key passes")
	}
	if p.Take(0x54) || p.Take(0x1FFFF) {
		t.Fatal("unarmed keys stay swallowed")
	}
	p.Clear()
	if p.Take(lctrl) {
		t.Fatal("clear forgets what is left")
	}
	p.Arm([]uint16{0x54})
	p.Arm([]uint16{0x59}) // a new lock replaces, never accumulates
	if p.Take(0x54) || !p.Take(0x59) {
		t.Fatal("arm must replace")
	}
}

func neutralSetup(mask ModMask, down ...uint16) (*neutraliser, *fakeSim, *fakeDriver) {
	sim, drv := &fakeSim{}, &fakeDriver{down: down}
	return newNeutraliser(sim, mask, drv), sim, drv
}

func TestNeutraliser_KeyDownBatchesOnce(t *testing.T) {
	n, sim, drv := neutralSetup(ModCtrl, lctrl)
	if err := n.KeyDown("a"); err != nil {
		t.Fatal(err)
	}
	if got, want := drv.sent(), [][]string{{"A2^", "av"}, {"A2v"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if len(sim.log()) != 0 {
		t.Fatalf("plain injection too: %v", sim.log())
	}
	n.KeyUp("a") // key-ups are not neutralised
	if sim.count("ku:a") != 1 || len(drv.sent()) != 2 {
		t.Fatalf("key-up: %v %v", sim.log(), drv.sent())
	}
}

func TestNeutraliser_NothingHeldIsPlain(t *testing.T) {
	n, sim, drv := neutralSetup(ModCtrl)
	n.KeyDown("a")
	n.MouseLeftDown()
	n.MouseRightDown()
	if got := sim.log(); !reflect.DeepEqual(got, []string{"kd:a", "ldown", "rdown"}) || len(drv.sent()) != 0 {
		t.Fatalf("log=%v batches=%v", got, drv.sent())
	}
}

func TestNeutraliser_OnlyMaskedFamiliesAndHeldSides(t *testing.T) {
	// Alt is held but only Ctrl is the trigger: untouched. Right Ctrl only: only it is lifted.
	n, sim, drv := neutralSetup(ModCtrl, lalt)
	n.KeyDown("a")
	if len(drv.sent()) != 0 || sim.count("kd:a") != 1 {
		t.Fatal("unmasked modifier must not be touched")
	}
	n2, _, drv2 := neutralSetup(ModCtrl|ModShift, rctrl, lshift)
	n2.KeyDown("t")
	if got, want := drv2.sent(), [][]string{{"A3^", "A0^", "tv"}, {"A3v", "A0v"}}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func TestNeutraliser_MouseButtons(t *testing.T) {
	n, sim, drv := neutralSetup(ModCtrl, lctrl)
	n.MouseLeftDown()
	n.MouseRightDown()
	n.MouseLeftUp()
	want := [][]string{{"A2^", "mleftv"}, {"A2v"}, {"A2^", "mrightv"}, {"A2v"}}
	if !reflect.DeepEqual(drv.sent(), want) || !reflect.DeepEqual(sim.log(), []string{"lup"}) {
		t.Fatalf("batches=%v log=%v", drv.sent(), sim.log())
	}
}

func TestNeutraliser_ScriptOwnTriggerFamily(t *testing.T) {
	// The script's own Ctrl+A while the user holds Ctrl: Ctrl is delivered, never lifted, and the
	// script's release must not leave Ctrl logically up.
	n, sim, drv := neutralSetup(ModCtrl, lctrl)
	n.KeyDown("ctrl")
	n.KeyDown("a")
	n.KeyUp("a")
	n.KeyUp("ctrl")
	// The script's own Ctrl goes through the driver as a batch of one (its release is skipped).
	if got, want := sim.log(), []string{"kd:a", "ku:a"}; !reflect.DeepEqual(got, want) || !reflect.DeepEqual(drv.sent(), [][]string{{"ctrlv"}}) {
		t.Fatalf("log=%v batches=%v", got, drv.sent())
	}
	n.KeyDown("b") // script released its own: the user's hold is neutralised again
	if len(drv.sent()) != 3 {
		t.Fatalf("after own release: %v", drv.sent())
	}
}

func TestNeutraliser_ScriptOwnModifierUserNotHolding(t *testing.T) {
	n, sim, drv := neutralSetup(ModCtrl)
	n.KeyDown("lctrl")
	n.KeyUp("lctrl")
	if got := drv.sent(); !reflect.DeepEqual(got, [][]string{{"lctrlv"}, {"lctrl^"}}) || len(sim.log()) != 0 {
		t.Fatalf("a release the user does not cover must go through the driver: %v %v", got, sim.log())
	}
}

func TestNeutraliser_UnownedModifierReleaseSkippedWhileUserHolds(t *testing.T) {
	n, sim, drv := neutralSetup(ModCtrl, lctrl)
	n.KeyUp("ctrl")
	if len(sim.log()) != 0 || len(drv.sent()) != 0 {
		t.Fatalf("released the user's Ctrl: %v %v", sim.log(), drv.sent())
	}
}

func TestNeutraliser_ScriptShiftUnderTriggerCtrl(t *testing.T) {
	// Trigger Ctrl+R, script Shift+A: Shift never goes down or up with Ctrl down (Ctrl+Shift would
	// switch the layout); each event is its own batch, Ctrl is not lifted across the stroke.
	n, sim, drv := neutralSetup(ModCtrl, lctrl)
	n.KeyDown("shift")
	n.KeyDown("a")
	n.KeyUp("a")
	n.KeyUp("shift")
	want := [][]string{
		{"E8v", "E8^", "A2^", "shiftv"}, {"A2v", "E8v", "E8^"},
		{"E8v", "E8^", "A2^", "av"}, {"A2v", "E8v", "E8^"}, // script holds Shift: tap, no modifier-only gesture
		{"E8v", "E8^", "A2^", "shift^"}, {"A2v", "E8v", "E8^"},
	}
	if got := drv.sent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	if got := sim.log(); !reflect.DeepEqual(got, []string{"ku:a"}) {
		t.Fatalf("plain: %v", got)
	}
}

func TestNeutraliser_ScriptCtrlUnderTriggerCtrlShift(t *testing.T) {
	// Trigger Ctrl+Shift+R, script Ctrl+A: Ctrl goes down while Shift is lifted, Shift comes back.
	n, sim, drv := neutralSetup(ModCtrl|ModShift, lctrl, lshift)
	n.KeyDown("ctrl")
	n.KeyDown("a")
	n.KeyUp("a")
	n.KeyUp("ctrl")
	want := [][]string{
		{"E8v", "E8^", "A0^", "ctrlv"}, {"A0v", "E8v", "E8^"},
		{"E8v", "E8^", "A0^", "av"}, {"A0v", "E8v", "E8^"},
	}
	if got := drv.sent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
	// The user holds Ctrl, so the script's release is skipped; ku:a is the only plain event.
	if got := sim.log(); !reflect.DeepEqual(got, []string{"ku:a"}) {
		t.Fatalf("plain: %v", got)
	}
}

func TestNeutraliser_ScriptModifierNothingHeldIsPlain(t *testing.T) {
	n, sim, drv := neutralSetup(ModCtrl)
	n.KeyDown("shift")
	n.KeyUp("shift")
	if want := [][]string{{"shiftv"}, {"shift^"}}; !reflect.DeepEqual(drv.sent(), want) || len(sim.log()) != 0 {
		t.Fatalf("log=%v batches=%v", sim.log(), drv.sent())
	}
}

// A script modifier's down and up always use the driver (one encoding), with or without a held
// trigger modifier; the user's own hold is never released by the script.
func TestNeutraliser_ModifierDownUpSymmetric(t *testing.T) {
	for _, name := range []string{"ctrl", "lctrl", "lalt"} {
		n, sim, drv := neutralSetup(ModCtrl)
		n.KeyDown(name)
		n.KeyUp(name)
		if want := [][]string{{name + "v"}, {name + "^"}}; !reflect.DeepEqual(drv.sent(), want) || len(sim.log()) != 0 {
			t.Fatalf("%s, nothing held: batches=%v plain=%v", name, drv.sent(), sim.log())
		}
	}
	for _, name := range []string{"ctrl", "lctrl"} { // user holds LCtrl: press goes out, release is skipped
		n, sim, drv := neutralSetup(ModCtrl, lctrl)
		n.KeyDown(name)
		n.KeyUp(name)
		if want := [][]string{{name + "v"}}; !reflect.DeepEqual(drv.sent(), want) || len(sim.log()) != 0 {
			t.Fatalf("%s, user holds Ctrl: batches=%v plain=%v", name, drv.sent(), sim.log())
		}
	}
	n, sim, drv := neutralSetup(ModCtrl, lctrl) // an Alt the user does not hold, Ctrl lifted around it
	n.KeyDown("lalt")
	n.KeyUp("lalt")
	want := [][]string{
		{"E8v", "E8^", "A2^", "laltv"}, {"A2v", "E8v", "E8^"},
		{"E8v", "E8^", "A2^", "lalt^"}, {"A2v", "E8v", "E8^"},
	}
	if !reflect.DeepEqual(drv.sent(), want) || len(sim.log()) != 0 {
		t.Fatalf("lalt under Ctrl: batches=%v plain=%v", drv.sent(), sim.log())
	}
}

func TestNeutraliser_SendErrorsSurface(t *testing.T) {
	n, _, drv := neutralSetup(ModCtrl, lctrl)
	drv.sendErr = fmt.Errorf("unknown key") // the only failure Send reports; SendInput failures are logged by the driver
	if err := n.KeyDown("nokey"); err == nil {
		t.Fatal("an unknown key must fail the key-down, as on the plain path")
	}
	n.MouseLeftDown() // must not panic or fall back to a plain click
	if len(drv.sent()) != 2 {
		t.Fatalf("batches=%v", drv.sent())
	}
}

func TestNeutraliser_KeyboardLockArmsTriggerKeysOnce(t *testing.T) {
	n, sim, drv := neutralSetup(ModCtrl, lctrl)
	drv.keys = []uint16{lctrl, 0x52}
	n.LockKeyboard()
	n.LockKeyboard()
	if len(drv.armed) != 1 || !reflect.DeepEqual(drv.armed[0], []uint16{lctrl, 0x52}) || sim.count("lockk") != 2 {
		t.Fatalf("armed=%v log=%v", drv.armed, sim.log())
	}
	n.UnlockKeyboard()
	if drv.cleared != 1 || sim.count("unlockk") != 1 {
		t.Fatalf("cleared=%d log=%v", drv.cleared, sim.log())
	}
	drv.keys = []uint16{0x52}
	n.LockKeyboard()
	n.UnlockAll()
	if len(drv.armed) != 2 || drv.cleared != 2 {
		t.Fatalf("armed=%v cleared=%d", drv.armed, drv.cleared)
	}
}

func TestExecuteNeutralized(t *testing.T) {
	script := model.Script{ID: "s", Enabled: true, RunMode: model.RunModeOnce, Actions: []model.Action{
		{Type: model.ActionKeyDown, Key: "a"}, {Type: model.ActionKeyUp, Key: "a"}, {Type: model.ActionMouseLeftClick}}}
	sim, drv := &fakeSim{}, &fakeDriver{down: []uint16{lctrl}}
	ex := NewExecutor(sim, nil, 1)
	ex.SetModifierDriver(drv)

	if err := ex.ExecuteNeutralized(context.Background(), script, nil, 0); err != nil {
		t.Fatal(err)
	}
	if drv.probes != 0 || len(drv.sent()) != 0 {
		t.Fatal("an empty mask must inject exactly as before")
	}
	base := sim.log()

	*sim = fakeSim{}
	if err := ex.ExecuteNeutralized(context.Background(), script, nil, ModCtrl); err != nil {
		t.Fatal(err)
	}
	if got := drv.sent(); !reflect.DeepEqual(got, [][]string{{"A2^", "av"}, {"A2v"}, {"A2^", "mleftv"}, {"A2v"}}) {
		t.Fatalf("batches=%v", got)
	}
	if got, want := sim.log(), []string{"ku:a", "lup", "unlockall"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("plain input: got %v (base run %v)", got, base)
	}
	if ex.inputSimulator != InputSimulatorInterface(sim) {
		t.Fatal("simulator not restored")
	}
}

// Without proof that the hook works nothing is put back, and the script's own release goes out.
func TestNeutraliser_BlindHookLeavesModifiersUp(t *testing.T) {
	n, _, drv := neutralSetup(ModCtrl, lctrl)
	drv.blind = true
	n.KeyDown("a")
	n.MouseLeftDown()
	n.KeyDown("shift")
	n.KeyDown("ctrl")
	n.KeyUp("ctrl")
	n.finish()
	want := [][]string{{"A2^", "av"}, {"A2^", "mleftv"}, {"E8v", "E8^", "A2^", "shiftv"}, {"ctrlv"}, {"ctrl^"}, {"A0^"}}
	if got := drv.sent(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

// A run with no trigger modifiers releases what its script left down, on every way out.
func TestExecuteNeutralized_PlainRunReleasesLeftoverModifiers(t *testing.T) {
	down := func(k string) model.Action { return model.Action{Type: model.ActionKeyDown, Key: k} }
	up := func(k string) model.Action { return model.Action{Type: model.ActionKeyUp, Key: k} }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, tc := range []struct {
		name string
		ctx  context.Context
		acts []model.Action
		want []string
	}{
		{"end", context.Background(), []model.Action{down("shift"), down("a")}, []string{"kd:shift", "kd:a", "unlockall", "ku:shift"}},
		{"released by the script", context.Background(), []model.Action{down("shift"), up("lshift")}, []string{"kd:shift", "ku:lshift", "unlockall"}},
		{"error", context.Background(), []model.Action{down("ctrl"), {Type: "bogus"}}, []string{"kd:ctrl", "unlockall", "ku:ctrl"}},
		{"stop", ctx, []model.Action{down("ctrl")}, []string{"unlockall"}},
	} {
		sim := &fakeSim{}
		ex := NewExecutor(sim, nil, 1)
		_ = ex.ExecuteNeutralized(tc.ctx, model.Script{ID: "s", RunMode: model.RunModeOnce, Actions: tc.acts}, nil, 0)
		if got := sim.log(); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: got %v want %v", tc.name, got, tc.want)
		}
	}
}
