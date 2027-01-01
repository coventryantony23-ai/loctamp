package main

import (
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testApp(t *testing.T) *App {
	a, err := openApp(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a.begin(30, append([]string(nil), kinds...))
	return a
}

func titles(a *App) string {
	var s []string
	for _, e := range a.ev {
		s = append(s, e.Title)
	}
	return strings.Join(s, ",")
}

func TestFiles(t *testing.T) {
	a, d := testApp(t), t.TempDir()
	put := func(n, s string) { os.WriteFile(filepath.Join(d, n), []byte(s), 0o600) }
	put("keep", "1")
	put("edit", "1")
	put("gone", "1")
	m := a.fileCheck(nil, []string{d}, "")
	if len(a.ev) != 1 {
		t.Fatal("the first scan must be silent:", titles(a))
	}
	put("edit", "22")
	put("new", "1")
	os.Remove(filepath.Join(d, "gone"))
	m = a.fileCheck(m, []string{d}, "")
	for _, w := range []string{"File modified", "File added", "File deleted"} {
		if strings.Count(titles(a), w) != 1 {
			t.Error("want one", w, "got", titles(a))
		}
	}
	n := len(a.ev)
	a.fileCheck(m, []string{d + "-missing", d}, "")
	os.Rename(d, d+"x") // an unplugged drive must not look like deleted files
	a.fileCheck(m, []string{d}, "")
	os.Rename(d+"x", d)
	if len(a.ev) != n {
		t.Error("unexpected:", titles(a))
	}
}

func TestDiffAndReload(t *testing.T) {
	a := testApp(t)
	if add, _, _, _ := a.diff("x", map[string]string{"a": "1"}); add != nil {
		t.Error("the first look must be silent")
	}
	add, gone, ch, _ := a.diff("x", map[string]string{"b": "1"})
	if len(add) != 1 || len(gone) != 1 || len(ch) != 0 {
		t.Error(add, gone, ch)
	}
	if add, gone, _, _ := a.diff("x", nil); add != nil || gone != nil {
		t.Error("not available must be silent")
	}
	a.save()
	b, _ := openApp(a.dir)
	if len(b.ev) != len(a.ev) || b.s.Snap["x"]["b"] != "1" || !b.s.On {
		t.Error("the log did not survive a restart")
	}
}

func TestReport(t *testing.T) {
	a := testApp(t)
	a.add(Event{Kind: kNet, Title: "Joined a Wi-Fi network", Info: "MyHome\nRouter MAC: X", Net: "MyHome"})
	a.add(Event{Kind: kFiles, Title: "File added", Info: "evil\nname"})
	a.s.Answers[3] = Answer{"No", "at\nwork"}
	a.device("net", "1A:2B:3C:4D:5E:6F", "phone", "192.168.1.5")
	r := a.report(false)
	for _, w := range []string{"[hidden]; Router MAC: X", "evil; name", "Was this me? No | My note: at; work", "1A:2B:3C:4D:5E:6F (random"} {
		if !strings.Contains(r, w) {
			t.Error("missing", w)
		}
	}
	if strings.Contains(r, "MyHome") || strings.Contains(a.report(true), "Joined") {
		t.Error("hidden or unmarked items leaked")
	}
	a.s.SaveDir = filepath.Join(a.dir, "out")
	if err := a.saveReport(); err != nil {
		t.Error(err)
	}
}

func TestEnd(t *testing.T) {
	a := testApp(t)
	if d := time.UnixMilli(a.s.End).Sub(time.Now()); d < 29*24*time.Hour {
		t.Error(d)
	}
	a.end("x")
	n := len(a.ev)
	a.add(Event{Kind: kUSB, Title: "y"})
	if len(a.ev) != n {
		t.Error("logged while off")
	}
}

func TestIncoming(t *testing.T) {
	a := testApp(t)
	ip := netip.MustParseAddr
	listen, live := map[uint16]bool{22: true, 8000: true}, map[string]time.Time{}
	c := []Conn{{LPort: 22, Remote: ip("192.0.2.77")}, {LPort: 50000, Remote: ip("192.0.2.78")}, {LPort: 8000, Remote: ip("127.0.0.1")}, {LPort: 8000, Remote: ip("203.0.113.9")}}
	arp := map[string]string{"192.0.2.77": "AC:DE:48:00:11:22"}
	a.incoming(listen, c, arp, live)
	a.incoming(listen, c, arp, live) // still connected: no second entry
	if len(a.ev) != 3 || a.ev[1].Title != "Incoming connection: SSH remote login" || !a.ev[1].Look || !strings.Contains(a.ev[1].Info, "MAC: AC:DE:48:00:11:22") || !strings.Contains(a.ev[2].Info, "MAC: not available") {
		t.Errorf("%+v", a.ev)
	}
}
