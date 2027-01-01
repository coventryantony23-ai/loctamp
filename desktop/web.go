package main

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"html/template"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// The window is a web page that only this computer can reach, and only with the secret key in the address.
func (a *App) serve() (string, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", err
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	key, host := hex.EncodeToString(b), l.Addr().String()
	url := "http://" + host + "/?key=" + key
	if err := writeFile(a.path("address"), []byte(url)); err != nil {
		return "", err
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /{$}", a.home)
	m.HandleFunc("GET /setup", a.setup)
	m.HandleFunc("GET /log", a.log)
	m.HandleFunc("GET /event", a.event)
	m.HandleFunc("GET /connections", a.connections)
	m.HandleFunc("GET /report", a.reportPage)
	m.HandleFunc("GET /report.txt", a.reportText)
	m.HandleFunc("GET /save", a.savePage)
	m.HandleFunc("POST /do", a.do)
	same := func(s string) bool { return subtle.ConstantTimeCompare([]byte(s), []byte(key)) == 1 }
	s := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Loctamp", version)
		h.Set("Cache-Control", "no-store")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'sha256-"+scriptHash+"'; connect-src 'self'; form-action 'self'; frame-ancestors 'none'; base-uri 'none'")
		if r.Host != host {
			http.Error(w, "Wrong address", http.StatusForbidden)
			return
		}
		if k := r.URL.Query().Get("key"); r.Method == "GET" && r.URL.Path == "/" && same(k) {
			http.SetCookie(w, &http.Cookie{Name: "loctamp", Value: key, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		c, err := r.Cookie("loctamp")
		if err != nil || !same(c.Value) {
			http.Error(w, "Please open Loctamp again from its icon.", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); r.Method == "POST" && o != "" && o != "null" && o != "http://"+host {
			http.Error(w, "Not allowed", http.StatusForbidden)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		m.ServeHTTP(w, r)
	})}
	go s.Serve(l)
	return url, nil
}

type item struct{ Kind, Name, Text string }

var items = []item{
	{kSign, "Sign-ins", "Locks, unlocks, sign-ins and wrong passwords"},
	{kRem, "Remote access", "Incoming connections, with IP and MAC where possible"},
	{kUSB, "USB", "Devices plugged in or removed"},
	{kNet, "Network", "Wi-Fi changes and devices on your network, with MAC"},
	{kBT, "Bluetooth", "Devices that connect, with MAC"},
	{kFiles, "File changes", "Added, modified or deleted in the folders below"},
	{kApps, "Programs", "Installed, updated or removed"},
	{kStart, "Startup and accounts", "Programs that start by themselves, and new users"},
}

func (a *App) page(w http.ResponseWriter, name string, d map[string]any) {
	d["Page"], d["Started"] = name, a.s.Start > 0
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := pages.ExecuteTemplate(w, name, d); err != nil {
		fmt.Fprintln(os.Stderr, "page:", err)
	}
}

func (a *App) home(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.s.Start == 0 {
		a.setupLocked(w)
		return
	}
	day := int((nowMS()-a.s.Start)/86400000) + 1
	if day > a.s.Days {
		day = a.s.Days
	}
	var look []Event
	for i := len(a.ev) - 1; i >= 0 && len(look) < 5; i-- {
		if a.ev[i].Look && a.s.Answers[a.ev[i].ID].Answer == "" {
			look = append(look, a.ev[i])
		}
	}
	a.page(w, "home", map[string]any{"On": a.s.On, "All": len(a.s.Kinds) == len(kinds), "Day": day, "Days": a.s.Days, "End": stamp(a.s.End),
		"Look": look, "S": a.status, "Auto": autostartOn(), "Need": a.status.LoginsNeed, "Devices": len(a.devices("net"))})
}

func (a *App) setup(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.setupLocked(w)
}

func (a *App) setupLocked(w http.ResponseWriter) {
	on := map[string]bool{}
	for _, k := range a.s.Kinds {
		on[k] = true
	}
	a.page(w, "setup", map[string]any{"Items": items, "On": on, "Days": a.s.Days, "Folders": strings.Join(a.s.Folders, "\n")})
}

func (a *App) log(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	k := r.URL.Query().Get("k")
	n, _ := strconv.Atoi(r.URL.Query().Get("n"))
	if n < 200 || n > 100000 {
		n = 200
	}
	type day struct {
		Name string
		Ev   []Event
	}
	var days []day
	shown, more := 0, false
	for i := len(a.ev) - 1; i >= 0; i-- {
		e := a.ev[i]
		if k != "" && e.Kind != k {
			continue
		}
		if shown == n {
			more = true
			break
		}
		shown++
		d := time.UnixMilli(e.TS).Format("Monday 2 January 2006")
		if len(days) == 0 || days[len(days)-1].Name != d {
			days = append(days, day{Name: d})
		}
		days[len(days)-1].Ev = append(days[len(days)-1].Ev, e)
	}
	a.page(w, "log", map[string]any{"DaysList": days, "K": k, "Kinds": append([]string{""}, append(append([]string(nil), kinds...), kRec)...), "More": more, "Next": n + 500})
}

var meanings = map[string]string{
	kSign:  "Compare the time with where you were. A wrong password can also be you.",
	kRem:   "Someone or something connected to this computer, or could now do so. File sharing and other devices at home can be normal. An unknown SSH, remote desktop or VNC connection is serious: disconnect from the network and change your password from another device.",
	kUSB:   "Keyboards, drives and phones all show here. Some harmful devices pretend to be a keyboard, so look twice at one you didn't plug in.",
	kNet:   "Phones, TVs and visitors' devices show up here. A changed router MAC is normal when you join another network or replace the router. If neither happened, someone may be intercepting the connection.",
	kBT:    "A MAC address identifies a device, not a person.",
	kFiles: "Programs and updates change files on their own too. This doesn't show which program or person did it.",
	kApps:  "Updates happen on their own. Look twice at a program you didn't install.",
	kStart: "Programs often add these when you install or update them. Spying programs also use them to start with the computer.",
	kRec:   "This is about the recording itself. Nothing is logged while the computer is off or asleep, or while Loctamp is closed.",
}

func (a *App) event(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	id, _ := strconv.Atoi(r.URL.Query().Get("id"))
	for _, e := range a.ev {
		if e.ID == id {
			a.page(w, "event", map[string]any{"E": e, "A": a.s.Answers[id], "Info": strings.Split(e.Info, "\n"), "Means": meanings[e.Kind]})
			return
		}
	}
	http.Error(w, "This event is no longer in the log.", http.StatusNotFound)
}

func (a *App) connections(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.page(w, "connections", map[string]any{"S": a.status, "Net": a.devices("net"), "BT": a.devices("bt"), "Me": a.devices("me"), "On": a.s.On})
}

func (a *App) reportPage(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.page(w, "report", map[string]any{"Hide": a.s.HideWifi, "Marked": a.s.Marked, "N": len(a.ev), "Script": template.JS(script)})
}

func (a *App) reportText(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	t, name := a.report(a.s.Marked), a.fileName()
	a.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	if r.URL.Query().Get("save") != "" {
		w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	}
	w.Write([]byte(t))
}

func (a *App) savePage(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	dir := a.s.SaveDir
	if dir == "" {
		if h, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(h, "Documents", "Loctamp")
		}
	}
	last := "Never"
	if a.s.Saved > 0 {
		last = stamp(a.s.Saved)
	}
	a.page(w, "save", map[string]any{"Dir": dir, "Set": a.s.SaveDir != "", "Every": a.s.Every, "Last": last, "Err": a.s.SaveErr, "Name": a.fileName(), "Where": a.dir})
}

func (a *App) do(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Too much text", http.StatusBadRequest)
		return
	}
	f, to := r.PostForm, "/"
	a.mu.Lock()
	defer a.mu.Unlock()
	switch f.Get("do") {
	case "start":
		days, _ := strconv.Atoi(f.Get("days"))
		if days != 7 && days != 30 && days != 365 {
			days = a.s.Days
		}
		want := append([]string(nil), kinds...)
		if f.Get("which") == "ticked" {
			want = nil
			for _, k := range kinds {
				for _, t := range f["kind"] {
					if t == k {
						want = append(want, k)
					}
				}
			}
		}
		if _, ok := f["folders"]; ok {
			a.s.Folders = nil
			for _, l := range strings.Split(f.Get("folders"), "\n") {
				if l = strings.TrimSpace(l); l != "" && filepath.IsAbs(l) {
					a.s.Folders = append(a.s.Folders, filepath.Clean(l))
				}
			}
		}
		if len(want) == 0 {
			to = "/setup"
		} else if !a.s.On {
			a.begin(days, want)
		}
	case "stop":
		if a.s.On {
			a.end("Logging stopped in the Loctamp window")
		}
	case "auto":
		if err := setAutostart(f.Get("v") == "on"); err != nil {
			http.Error(w, "That didn't work: "+err.Error(), http.StatusInternalServerError)
			return
		}
		a.add(Event{Kind: kRec, Title: "Start at sign-in turned " + map[bool]string{true: "on", false: "off"}[f.Get("v") == "on"]})
	case "answer":
		id, _ := strconv.Atoi(f.Get("id"))
		n := a.s.Answers[id]
		if v := f.Get("answer"); v == "Yes" || v == "No" || v == "Not sure" {
			n.Answer = v
		}
		n.Note = strings.TrimSpace(f.Get("note"))
		a.s.Answers[id] = n
		to = "/event?id=" + strconv.Itoa(id)
	case "device":
		to = "/connections"
		if m := macClean(strings.TrimSpace(f.Get("mac"))); m != "" {
			a.device("me", m, strings.TrimSpace(f.Get("name")), "")
		}
	case "options":
		a.s.HideWifi, a.s.Marked, to = f.Get("hide") != "", f.Get("marked") != "", "/report"
	case "save":
		to = "/save"
		a.s.SaveDir = strings.TrimSpace(f.Get("dir"))
		a.s.Every, _ = strconv.Atoi(f.Get("every"))
		if err := a.saveReport(); err != nil {
			a.s.SaveErr = err.Error()
		}
	case "clear":
		to = "/save"
		if f.Get("sure") == "yes" {
			a.ev, a.s.Answers = nil, map[int]Answer{}
			os.Remove(a.path("events.jsonl"))
			a.add(Event{Kind: kRec, Title: "Log deleted", Info: "Earlier events were removed in the Loctamp window."})
		}
	case "quit":
		a.add(Event{Kind: kRec, Title: "Loctamp closed from its window"})
		a.s.Alive = nowMS()
		a.save()
		os.Remove(a.path("address"))
		fmt.Fprint(w, "Loctamp is closed. Nothing is being recorded. You can close this tab.")
		go func() { time.Sleep(500 * time.Millisecond); os.Exit(0) }()
		return
	}
	a.save()
	http.Redirect(w, r, to, http.StatusSeeOther)
}

func osName() string {
	return map[string]string{"windows": "Windows", "linux": "Linux"}[runtime.GOOS] + osDetail()
}
