package main

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const (
	kSign  = "Sign-in"
	kRem   = "Remote"
	kUSB   = "USB"
	kNet   = "Network"
	kBT    = "Bluetooth"
	kFiles = "Files"
	kApps  = "Apps"
	kStart = "Startup"
	kRec   = "Recording"
)

var kinds = []string{kSign, kRem, kUSB, kNet, kBT, kFiles, kApps, kStart}

// Event is one line of the log. Net holds a Wi-Fi name that also appears in Info, so a report can hide it.
type Event struct {
	ID    int    `json:"id"`
	TS    int64  `json:"ts"` // Unix milliseconds
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Info  string `json:"info,omitempty"`
	Net   string `json:"net,omitempty"`
	Lock  string `json:"lock,omitempty"`
	Look  bool   `json:"look,omitempty"`
}

type Answer struct{ Answer, Note string }

// Device is a network or Bluetooth device, or one the person typed in.
type Device struct {
	Name, IP, Src string
	First, Seen   int64
}

type State struct {
	On                bool
	Kinds             []string
	Days              int
	Start, End, Alive int64
	Folders           []string
	SaveDir, SaveErr  string
	Every             int
	Saved, Tried      int64
	HideWifi, Marked  bool
	LastLogin         int64
	Answers           map[int]Answer
	Devices           map[string]Device            // "src|MAC"
	Snap              map[string]map[string]string // last known values, so changes while closed are seen
}

type App struct {
	mu         sync.Mutex
	dir        string
	s          State
	ev         []Event
	resetFiles bool
	lock       string // "locked", "unlocked" or ""
	status     Status
}

// Status is what the Home and Connections screens show about right now.
type Status struct {
	Incoming        []string
	Remote          []string
	SSID, RouterMAC string
	LoginsNeed      string
}

func openApp(dir string) (*App, error) {
	a := &App{dir: dir}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	a.s = State{Days: 30, Kinds: append([]string(nil), kinds...), Every: 1, HideWifi: true, Folders: defaultFolders()}
	if b, err := os.ReadFile(a.path("state.json")); err == nil {
		if err := json.Unmarshal(b, &a.s); err != nil {
			os.Rename(a.path("state.json"), a.path("state-damaged.json"))
		}
	}
	if a.s.Answers == nil {
		a.s.Answers = map[int]Answer{}
	}
	if a.s.Devices == nil {
		a.s.Devices = map[string]Device{}
	}
	if a.s.Snap == nil {
		a.s.Snap = map[string]map[string]string{}
	}
	if f, err := os.Open(a.path("events.jsonl")); err == nil {
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
		for sc.Scan() {
			var e Event
			if json.Unmarshal(sc.Bytes(), &e) == nil && e.ID > 0 {
				a.ev = append(a.ev, e)
			}
		}
		f.Close()
	}
	return a, nil
}

func (a *App) path(n string) string { return filepath.Join(a.dir, n) }

// writeFile replaces a file in one step, so a power cut cannot leave half of it.
func writeFile(p string, b []byte) error {
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// save must be called with mu held.
func (a *App) save() {
	if b, err := json.Marshal(a.s); err == nil {
		writeFile(a.path("state.json"), b)
	}
}

func (a *App) wants(kind string) bool {
	if !a.s.On {
		return false
	}
	if kind == kRec {
		return true
	}
	for _, k := range a.s.Kinds {
		if k == kind {
			return true
		}
	}
	return false
}

func nowMS() int64 { return time.Now().UnixMilli() }

// add must be called with mu held. ts 0 means now.
func (a *App) add(e Event) {
	if !a.wants(e.Kind) {
		return
	}
	if e.TS == 0 {
		e.TS = nowMS()
		e.Lock = a.lock
	}
	e.ID = 1
	if n := len(a.ev); n > 0 {
		e.ID = a.ev[n-1].ID + 1
	}
	a.ev = append(a.ev, e)
	b, _ := json.Marshal(e)
	if f, err := os.OpenFile(a.path("events.jsonl"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		f.Write(append(b, '\n'))
		f.Close()
	}
}

func (a *App) begin(days int, want []string) {
	n := nowMS()
	a.s.On, a.s.Days, a.s.Kinds = true, days, want
	a.s.Start, a.s.Alive, a.s.LastLogin = n, n, n
	a.s.End = time.UnixMilli(n).AddDate(0, 0, days).UnixMilli()
	a.s.Snap = map[string]map[string]string{}
	a.resetFiles = true
	a.add(Event{Kind: kRec, Title: "Logging started", Info: plural(days, "day")})
	a.save()
}

func (a *App) end(title string) {
	a.add(Event{Kind: kRec, Title: title})
	a.s.On = false
	a.save()
}

// diff compares now with the last known values and remembers now.
// The first time, and when now is nil (not available), it reports nothing.
func (a *App) diff(key string, now map[string]string) (added, removed, changed []string, old map[string]string) {
	if now == nil {
		return
	}
	old, known := a.s.Snap[key]
	a.s.Snap[key] = now
	if !known {
		return nil, nil, nil, nil
	}
	for k, v := range now {
		if o, ok := old[k]; !ok {
			added = append(added, k)
		} else if o != v {
			changed = append(changed, k)
		}
	}
	for k := range old {
		if _, ok := now[k]; !ok {
			removed = append(removed, k)
		}
	}
	return
}
