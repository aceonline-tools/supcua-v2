package diag

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testRecorder(t *testing.T, max int64, sample func() Sample) (*Recorder, string) {
	t.Helper()
	dir := t.TempDir()
	s, err := openSink([]string{dir}, max)
	if err != nil {
		t.Fatal(err)
	}
	if sample == nil {
		sample = func() Sample { return Sample{} }
	}
	t.Cleanup(s.close) // Windows cannot remove a TempDir with an open file
	return newRecorder(s, 64, sample), filepath.Join(dir, FileName)
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// An ordinary key never reaches the file in an identifiable form: not through any producer kind, for any code.
func TestOrdinaryKeyNeverIdentifiable(t *testing.T) {
	rc, path := testRecorder(t, 1<<20, nil)
	rc.r = newRing(4096)
	lines := 0
	for vk := uint16(1); vk < 0xFF; vk++ {
		if IsModifier(vk) {
			continue
		}
		for _, k := range []Kind{KHook, KSwallow, KInjBefore} {
			lines++
			rc.put(Entry{Kind: k, Src: SrcCombo, VK: vk, Scan: 0x1E, Flags: 0xB3, Up: vk%2 == 0, Class: 2, Aux: uint8(VSwallowed)})
		}
	}
	rc.step()
	rc.sink.close()
	out := read(t, path)
	body := out[strings.Index(out, "seq="):]
	for _, l := range strings.Split(strings.TrimSpace(body), "\n") {
		if !strings.Contains(l, "other-key") {
			t.Fatalf("line without the anonymous form: %q", l)
		}
		for _, bad := range []string{"scan=", "flags=", "makecode", "sendflags", "key=other"} {
			if strings.Contains(l, bad) {
				t.Fatalf("line keeps %q for an ordinary key: %q", bad, l)
			}
		}
	}
	if n := strings.Count(body, "\n"); n != lines {
		t.Fatalf("%d lines for %d events", n, lines)
	}
	if !strings.Contains(out, "Privacy:") || !strings.Contains(out[:400], "other-key") {
		t.Fatal("the privacy statement is not at the top of the file")
	}
}

func TestModifierKeepsItsName(t *testing.T) {
	rc, path := testRecorder(t, 1<<20, nil)
	rc.put(Entry{Kind: KHook, Src: SrcCombo, VK: 0xA2, Scan: 0x1D, Flags: 0x10, Up: true})
	rc.step()
	if got := read(t, path); !strings.Contains(got, "HOOK src=combo key=LCtrl up scan=1D flags=injected marker=none") {
		t.Fatalf("got %q", got)
	}
}

func TestRingOverflowIsCounted(t *testing.T) {
	rc, path := testRecorder(t, 1<<20, nil) // ring of 64
	for i := 0; i < 100; i++ {
		rc.put(Entry{Kind: KHook, Src: SrcCombo, VK: 0xA2})
	}
	rc.step()
	out := read(t, path)
	if n := strings.Count(out, "HOOK src=combo"); n != 64 {
		t.Fatalf("kept %d, want 64", n)
	}
	if !strings.Contains(out, "DROPPED 36 entries lost") {
		t.Fatalf("overflow not reported:\n%s", out)
	}
	rc.put(Entry{Kind: KHook, Src: SrcCombo, VK: 0xA3}) // room again after the drain
	rc.step()
	if !strings.Contains(read(t, path), "key=RCtrl") {
		t.Fatal("ring did not recover after a drain")
	}
}

func TestSeqAndTimeAreOrdered(t *testing.T) {
	rc, _ := testRecorder(t, 1<<20, nil)
	for i := 0; i < 20; i++ {
		rc.put(Entry{Kind: KHook, VK: 0xA2})
	}
	var last Entry
	for i := 0; ; i++ {
		e, ok := rc.r.pop()
		if !ok {
			break
		}
		if i > 0 && (e.Seq <= last.Seq || e.T < last.T) {
			t.Fatalf("not ordered: %+v after %+v", e, last)
		}
		last = e
	}
}

func TestRotationKeepsNewestAndHeader(t *testing.T) {
	rc, path := testRecorder(t, 4000, nil)
	rc.r = newRing(1024)
	for i := 0; i < 300; i++ {
		rc.put(Entry{Kind: KHook, Src: SrcCombo, VK: 0xA2, Up: i%2 == 0, Scan: uint16(i)})
		rc.step()
	}
	rc.sink.close()
	out := read(t, path)
	if len(out) > 4000+400 {
		t.Fatalf("file grew to %d bytes with a 4000 limit", len(out))
	}
	if !strings.HasPrefix(out, "# supcua-v2 DIAGNOSTIC LOG") || !strings.Contains(out, "older lines dropped") {
		t.Fatalf("header or rotation marker missing:\n%s", out[:300])
	}
	if !strings.Contains(out, "scan=12B ") { // the newest entry (i=299) survives; the oldest is gone
		t.Fatalf("newest entry lost")
	}
	if strings.Contains(out, "seq=1 ") {
		t.Fatal("oldest entry kept")
	}
}

func TestSinkFallsBackToNextDir(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "file")
	os.WriteFile(bad, nil, 0o644) // a file where a directory is needed
	good := t.TempDir()
	s, err := openSink([]string{bad, good}, 1<<20)
	if err != nil || filepath.Dir(s.path) != good {
		t.Fatalf("sink %v err %v", s, err)
	}
	s.close()
}

func TestRecorderRunEndSnapshotsTwiceAndLongDownLineIsWritten(t *testing.T) {
	s := Sample{Win: 1 << 2, HookMirror: 1 << 2, HookUser: 1 << 2, HookLogical: 1 << 2, Fg: 1}
	rc, path := testRecorder(t, 1<<20, func() Sample { return s })
	rc.put(Entry{Kind: KRun, Aux: RunBeginCode, N: FamCtrl, M: ModeOnce})
	rc.put(Entry{Kind: KRun, Aux: RunEndCode, M: EndDone})
	rc.step()
	if got := read(t, path); !strings.Contains(got, "RUN-START mode=once trigger-mods=ctrl") || !strings.Contains(got, "SNAPSHOT at=run-end windows=[LCtrl]") {
		t.Fatalf("run end:\n%s", got)
	}
	rc.snapAt = rc.now() - 1
	rc.step()
	if !strings.Contains(read(t, path), "SNAPSHOT at=run-end+500ms") {
		t.Fatal("second snapshot missing")
	}
	rc.det.since[2], rc.det.pending[2] = rc.now()-LongDownAfter-1, true
	rc.step()
	if !strings.Contains(read(t, path), "LONG-DOWN key=LCtrl") {
		t.Fatal("recorder wrote no LONG-DOWN line")
	}
}

func TestLinesOfEveryKindFormat(t *testing.T) {
	for _, e := range []Entry{
		{Kind: KInjBefore, Path: PathSettle, VK: 0xA2, Up: true, N: 0, M: 1},
		{Kind: KInjAfter, Path: PathPlain, N: 1, M: 1},
		{Kind: KSwallow, Src: SrcLock, Aux: uint8(VSwallowed), VK: 0xA3, Held: true},
		{Kind: KState, Src: SrcCombo, Aux: StHookLost},
		{Kind: KSlow, Src: SrcCombo, N: 7000},
		{Kind: KDecision, Aux: DecSettle, VK: 0xA2},
		{Kind: KMem, Aux: MemLearn, N: 0x04<<16 | 0x04<<24},
		{Kind: KLive, N: 3, M: 3},
		{Kind: KLive, N: 3},
		{Kind: KCombo, Aux: CmbFiredHook, N: FamCtrl | FamCtrl<<8 | FamCtrl<<16},
	} {
		if l := e.Line(); strings.Contains(l, "?") && e.Kind != KState || len(l) < 20 {
			t.Errorf("kind %d formats as %q", e.Kind, l)
		}
	}
	if l := (Entry{Kind: KMem, Aux: MemLearn, N: 0x04<<16 | 0x04<<24}).Line(); !strings.Contains(l, "user-held=[]->[LCtrl] logical=[]->[LCtrl]") {
		t.Fatal(l)
	}
	if l := (Entry{Kind: KCombo, Aux: CmbFiredUnseen, N: FamCtrl | FamCtrl<<16}).Line(); !strings.Contains(l, "COMBO bound-hotkey-key fired-by-WM_HOTKEY-unseen user-held=ctrl logical=none windows-sampled=ctrl") {
		t.Fatal(l)
	}
}

func TestPutAllocatesNothingAndSurvivesConcurrentProducers(t *testing.T) {
	rc, _ := testRecorder(t, 1<<20, nil)
	rc.r = newRing(1 << 14)
	e := Entry{Kind: KHook, Src: SrcCombo, VK: 0xA2, Scan: 0x1D, Flags: 0x10, Class: 2}
	if n := testing.AllocsPerRun(200, func() { rc.put(e) }); n != 0 {
		t.Fatalf("put allocates %v", n)
	}
	done := make(chan struct{})
	for g := 0; g < 4; g++ {
		go func() {
			for i := 0; i < 1000; i++ {
				rc.put(e)
			}
			done <- struct{}{}
		}()
	}
	for g := 0; g < 4; g++ {
		<-done
	}
	rc.step()
	if rc.r.dropped.Load() != 0 {
		t.Log("some entries dropped, counted:", rc.r.dropped.Load())
	}
}

// seq is the slot position: the file is in seq order and no number is skipped, whatever the producers do.
func TestSeqIsConsecutiveWithSeveralProducers(t *testing.T) {
	rc, _ := testRecorder(t, 1<<20, nil)
	rc.r = newRing(1 << 15)
	done := make(chan struct{})
	for g := 0; g < 8; g++ {
		go func() {
			for i := 0; i < 2000; i++ {
				rc.put(Entry{Kind: KHook, VK: 0xA2})
			}
			done <- struct{}{}
		}()
	}
	for g := 0; g < 8; g++ {
		<-done
	}
	var want uint64 = 1
	for {
		e, ok := rc.r.pop()
		if !ok {
			break
		}
		if e.Seq != want {
			t.Fatalf("seq %d where %d was due", e.Seq, want)
		}
		want++
	}
	if want != 8*2000+1 {
		t.Fatalf("popped %d", want-1)
	}
}

func TestConsumerLinesTakeTheirPlaceInSeqOrder(t *testing.T) {
	rc, path := testRecorder(t, 1<<20, func() Sample { return sample() })
	rc.put(Entry{Kind: KRun, Aux: RunEndCode, M: EndDone})
	rc.step()
	var last uint64
	for _, l := range strings.Split(strings.TrimSpace(read(t, path)[strings.Index(read(t, path), "seq="):]), "\n") {
		var n uint64
		if _, err := fmt.Sscanf(l, "seq=%d", &n); err != nil || n != last+1 {
			t.Fatalf("line %q after seq %d", l, last)
		}
		last = n
	}
}

func sample() Sample {
	return Sample{Win: 1 << 2, HookMirror: 1 << 2, HookUser: 1 << 2, HookLogical: 1 << 2, Fg: 1}
}

func ticks(d *Detector, from, to int64, s Sample) (out []string) {
	for now := from; now < to; now += 100_000 {
		out = append(out, d.Tick(now, s)...)
	}
	return
}

// A modifier Windows reads as down for over 2 s with no script running: one line with the views, one when it ends.
func TestLongDownGivesOneLineAndOneEndLine(t *testing.T) {
	var d Detector
	d.Feed(Entry{Kind: KHook, Src: SrcCombo, VK: 0xA2, T: 100, Class: 0})
	d.Feed(Entry{Kind: KInjBefore, Path: PathBatchRestore, VK: 0xA2, T: 200})
	d.Feed(Entry{Kind: KInjAfter, Path: PathBatch, N: 3, M: 3, T: 201})
	d.Feed(Entry{Kind: KHook, Src: SrcCombo, VK: 0xA2, T: 202, Class: 1})
	got := ticks(&d, 1000, 6_000_000, sample())
	if len(got) != 1 {
		t.Fatalf("want one LONG-DOWN line, got %q", got)
	}
	for _, want := range []string{"LONG-DOWN key=LCtrl windows=down", "hook-seen=down", "hook-user-held=down", "hook-logical=down",
		"last-hook-event=combo down marker=ours", "last-injection=inject path=batch-restore down", "accepted=3 of=3 err=0", "foreground=normal"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("lacks %q:\n%s", want, got[0])
		}
	}
	if strings.Contains(got[0], "hardware") {
		t.Fatal("the line must claim nothing about the hardware")
	}
	d.Feed(Entry{Kind: KHook, Src: SrcCombo, VK: 0xA2, Up: true, T: 6_050_000})
	end := d.Tick(6_100_000, Sample{Fg: 1})
	if len(end) != 1 || !strings.HasPrefix(end[0], "LONG-DOWN-ENDED key=LCtrl") || !strings.Contains(end[0], "ended-by=combo up") {
		t.Fatalf("end line: %q", end)
	}
	if more := d.Tick(6_200_000, Sample{Fg: 1}); len(more) != 0 {
		t.Fatalf("repeated: %q", more)
	}
}

func TestLongDownIgnoresShortHoldsAndRunningScripts(t *testing.T) {
	var d Detector
	if got := ticks(&d, 0, LongDownAfter-100_000, sample()); len(got) != 0 {
		t.Fatalf("early: %q", got)
	}
	d.Tick(LongDownAfter, Sample{Fg: 1}) // released in time
	if got := ticks(&d, LongDownAfter+100_000, 2*LongDownAfter, sample()); len(got) != 0 {
		t.Fatalf("timer not reset: %q", got)
	}
	var r Detector
	r.Feed(Entry{Kind: KRun, Aux: RunBeginCode})
	if got := ticks(&r, 0, 10_000_000, sample()); len(got) != 0 {
		t.Fatalf("reported while a script runs: %q", got)
	}
	r.Feed(Entry{Kind: KRun, Aux: RunEndCode})
	if got := ticks(&r, 10_000_000, 13_000_000, sample()); len(got) != 1 {
		t.Fatalf("after the run: %q", got)
	}
}
