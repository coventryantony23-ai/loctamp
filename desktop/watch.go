package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Conn struct {
	LPort  uint16
	Remote netip.Addr
	PID    int
}

type Login struct {
	TS    int64 // Unix milliseconds
	Title string
	Info  string
	Look  bool
}

var remotePorts = map[uint16]string{22: "SSH remote login", 3389: "Remote desktop", 5900: "VNC screen sharing", 445: "File sharing", 5985: "Windows remote management", 23: "Telnet"}

// Programs that let someone control a computer from elsewhere. They are often used for honest reasons.
var remoteApps = []string{"anydesk", "teamviewer", "rustdesk", "vncserver", "winvnc", "tvnserver", "x11vnc", "remoting_host", "chrome-remote-desktop", "screenconnect", "splashtop", "srserver", "logmein", "ammyy", "supremo", "dwagent", "ultraviewer", "gnome-remote-desktop", "krfb", "xrdp"}

func macClean(m string) string {
	h, err := net.ParseMAC(m)
	if err != nil || len(h) != 6 || h[0]&1 == 1 || h.String() == "00:00:00:00:00:00" {
		return ""
	}
	return strings.ToUpper(h.String())
}

// macNote marks the addresses that phones and computers make up for privacy.
func macNote(m string) string {
	if h, err := net.ParseMAC(m); err == nil && h[0]&2 != 0 {
		return m + " (random, can change)"
	}
	return m
}

func isOwn(ip netip.Addr) bool {
	l, _ := net.InterfaceAddrs()
	for _, x := range l {
		if p, err := netip.ParsePrefix(x.String()); err == nil && p.Addr() == ip {
			return true
		}
	}
	return false
}

func (a *App) watch() {
	a.mu.Lock()
	if a.s.On {
		if gap := nowMS() - a.s.Alive; gap > 5*60000 {
			a.add(Event{Kind: kRec, Title: "Gap in logging", Info: "Nothing was recorded for some or all of " + stamp(a.s.Alive) + " to " + stamp(nowMS()) + ". The computer was off, or Loctamp was not running."})
		}
		a.add(Event{Kind: kRec, Title: "Loctamp opened"})
	}
	a.mu.Unlock()
	files := loadFiles(a.path("files.json"))
	live := map[string]time.Time{} // incoming connections already logged
	last := time.Now().Round(0)    // wall clock only, so sleep is noticed
	for n := 0; ; n++ {
		a.mu.Lock()
		on, reset := a.s.On, a.resetFiles
		a.resetFiles = false
		folders, savedir := append([]string(nil), a.s.Folders...), a.s.SaveDir
		a.mu.Unlock()
		if reset {
			files, n, live = nil, 0, map[string]time.Time{}
		}
		if on {
			now := time.Now().Round(0)
			if d := now.Sub(last); d > 3*time.Minute || d < -time.Minute {
				a.mu.Lock()
				a.add(Event{Kind: kRec, Title: "Gap in logging", Info: "From " + last.Format("2006-01-02 15:04:05") + " to " + now.Format("2006-01-02 15:04:05") + ". The computer was asleep, or its clock was changed."})
				a.mu.Unlock()
			}
			last = now
			a.fast(live)
			if n%3 == 0 {
				a.medium()
			}
			if n%12 == 0 {
				a.slow()
			}
			if n%60 == 0 {
				a.startupCheck()
				if a.wantsSafe(kFiles) {
					files = a.fileCheck(files, folders, savedir)
				}
			}
			last = time.Now().Round(0) // a long scan is not a gap
		} else {
			last = time.Now().Round(0)
		}
		time.Sleep(5 * time.Second)
	}
}

func (a *App) wantsSafe(k string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.wants(k)
}

// fast runs every 5 seconds: lock, USB and incoming connections.
func (a *App) fast(live map[string]time.Time) {
	lock := lockState()
	usb := usbDevices()
	listen, conns := tcpTable()
	arp := arpTable()
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.s.On {
		return
	}
	if lock != "" {
		if a.lock != "" && a.lock != lock {
			a.lock = lock
			a.add(Event{Kind: kSign, Title: "Computer " + lock})
		}
		a.lock = lock
	}
	add, gone, _, old := a.diff("usb", usb)
	for _, k := range add {
		a.add(Event{Kind: kUSB, Title: "USB device connected", Info: usb[k] + "\nID: " + k, Look: true})
	}
	for _, k := range gone {
		a.add(Event{Kind: kUSB, Title: "USB device removed", Info: old[k] + "\nID: " + k})
	}

	a.status.Incoming, a.status.Remote = nil, nil
	on := map[string]string{}
	for p, name := range remotePorts {
		if listen[p] {
			on[name] = "on"
			a.status.Remote = append(a.status.Remote, name)
		}
	}
	sort.Strings(a.status.Remote)
	if listen != nil {
		add, gone, _, _ = a.diff("remote", on)
		for _, k := range add {
			a.add(Event{Kind: kRem, Title: k + " turned on", Info: "Other computers can now try to connect.", Look: true})
		}
		for _, k := range gone {
			a.add(Event{Kind: kRem, Title: k + " turned off"})
		}
	}
	a.incoming(listen, conns, arp, live)
}

// incoming logs who connected to this computer. Call with mu held.
func (a *App) incoming(listen map[uint16]bool, conns []Conn, arp map[string]string, live map[string]time.Time) {
	for _, c := range conns {
		ip := c.Remote
		if !listen[c.LPort] || ip.IsLoopback() || isOwn(ip) {
			continue
		}
		what, known := remotePorts[c.LPort]
		if !known {
			what = fmt.Sprintf("port %d", c.LPort)
		}
		a.status.Incoming = append(a.status.Incoming, what+" from "+ip.String())
		key := fmt.Sprint(ip, c.LPort)
		t, seen := live[key]
		live[key] = time.Now()
		if seen && time.Since(t) < 10*time.Minute {
			continue
		}
		mac := "not available. It is outside your network, or hidden by your router."
		if m := arp[ip.String()]; m != "" {
			mac = macNote(m)
		}
		info := "From: " + ip.String() + "\nMAC: " + mac
		if p := processName(c.PID); p != "" {
			info += "\nProgram: " + p
		}
		a.add(Event{Kind: kRem, Title: "Incoming connection: " + what, Info: info, Look: known})
	}
}

// medium runs every 15 seconds.
func (a *App) medium() {
	bt := bluetooth()
	sess := sessions()
	running := map[string]string{}
	for _, p := range processes() {
		l := strings.ToLower(p)
		for _, r := range remoteApps {
			if strings.HasPrefix(l, r) {
				running[r] = p
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.s.On {
		return
	}
	add, gone, _, old := a.diff("bt", bt)
	for _, m := range add {
		a.add(Event{Kind: kBT, Title: "Bluetooth device connected", Info: bt[m] + "\nMAC: " + macNote(m), Look: a.device("bt", m, bt[m], "")})
	}
	for m := range bt {
		a.device("bt", m, bt[m], "")
	}
	for _, m := range gone {
		a.add(Event{Kind: kBT, Title: "Bluetooth device disconnected", Info: old[m] + "\nMAC: " + macNote(m)})
	}
	add, gone, _, _ = a.diff("sessions", sess)
	for _, k := range add {
		a.add(Event{Kind: kSign, Title: "Someone signed in", Info: k, Look: sess[k] == "remote"})
	}
	for _, k := range gone {
		a.add(Event{Kind: kSign, Title: "Sign-in ended", Info: k})
	}
	add, gone, _, old = a.diff("remoteapps", running)
	for _, k := range add {
		a.add(Event{Kind: kRem, Title: "Remote control program started", Info: running[k], Look: true})
	}
	for _, k := range gone {
		a.add(Event{Kind: kRem, Title: "Remote control program stopped", Info: old[k]})
	}
}

// device remembers a device and returns true the first time it is seen. Call with mu held.
func (a *App) device(src, mac, name, ip string) bool {
	d, known := a.s.Devices[src+"|"+mac]
	if !known {
		d = Device{Src: src, First: nowMS()}
	}
	if name != "" || d.Name == "" {
		d.Name = name
	}
	if d.Name == "" {
		d.Name = "No name"
	}
	d.IP, d.Seen = ip, nowMS()
	a.s.Devices[src+"|"+mac] = d
	return !known
}

func hostName(ip string) string {
	ctx, stop := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer stop()
	if n, err := net.DefaultResolver.LookupAddr(ctx, ip); err == nil && len(n) > 0 {
		return strings.TrimSuffix(n[0], ".")
	}
	return ""
}

// slow runs every minute: sign-in history, network, apps, and saving.
func (a *App) slow() {
	a.mu.Lock()
	since, firstNet := a.s.LastLogin, a.s.Snap["gw"] == nil
	known := map[string]bool{}
	for k := range a.s.Devices {
		known[k] = true
	}
	a.mu.Unlock()

	logins, need := loginHistory(since)
	arp := arpTable()
	gw := gateway()
	ssid := wifiName()
	app := installedApps()
	names, looked := map[string]string{}, 0
	for ip, m := range arp {
		if !known["net|"+m] && looked < 20 {
			names[m] = hostName(ip)
			looked++
		}
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.s.On {
		return
	}
	a.s.Alive = nowMS()
	a.status.LoginsNeed = need
	for _, l := range logins {
		if l.TS > a.s.LastLogin {
			a.s.LastLogin = l.TS
		}
		a.add(Event{Kind: kSign, TS: l.TS, Title: l.Title, Info: l.Info, Look: l.Look})
	}

	a.status.SSID, a.status.RouterMAC = ssid, arp[gw]
	netNow := map[string]string{"wifi": ssid}
	if _, _, ch, old := a.diff("wifi", netNow); len(ch) > 0 {
		if ssid == "" {
			a.add(Event{Kind: kNet, Title: "Left Wi-Fi", Info: old["wifi"], Net: old["wifi"]})
		} else {
			a.add(Event{Kind: kNet, Title: "Joined a Wi-Fi network", Info: ssid + "\nRouter MAC: " + arp[gw], Net: ssid})
		}
	}
	if m := arp[gw]; gw != "" && m != "" {
		if _, _, ch, old := a.diff("gw", map[string]string{"ip": gw, "mac": m}); len(ch) > 0 && old["ip"] == gw {
			a.add(Event{Kind: kNet, Title: "Router MAC changed", Info: "Router: " + gw + "\nWas: " + old["mac"] + "\nNow: " + m, Look: true})
		}
	}
	if a.wants(kNet) {
		for ip, m := range arp {
			if a.device("net", m, names[m], ip) && !firstNet {
				a.add(Event{Kind: kNet, Title: "New device on your network", Info: a.s.Devices["net|"+m].Name + "\nMAC: " + macNote(m) + "\nIP address: " + ip})
			}
		}
	}
	add, gone, ch, old := a.diff("apps", app)
	if len(app) == 0 {
		gone = nil
	}
	for i, k := range add {
		if i == 50 {
			a.add(Event{Kind: kApps, Title: "More programs installed", Info: fmt.Sprintf("%d more at the same time", len(add)-50)})
			break
		}
		a.add(Event{Kind: kApps, Title: "Program installed", Info: k + " " + app[k]})
	}
	for _, k := range gone {
		a.add(Event{Kind: kApps, Title: "Program removed", Info: k})
	}
	for _, k := range ch {
		a.add(Event{Kind: kApps, Title: "Program updated", Info: k + "\nVersion: " + old[k] + " to " + app[k]})
	}

	if nowMS() >= a.s.End {
		a.end("Logging finished")
		a.autoSave(true)
		go notify("Recording finished. Your report is ready.")
	} else {
		a.autoSave(false)
	}
	a.save()
}

// startupCheck runs every 5 minutes.
func (a *App) startupCheck() {
	st, us := startupItems(), accounts()
	exe, _ := os.Executable()
	for k, v := range st {
		if exe != "" && strings.Contains(strings.ToLower(k+v), strings.ToLower(exe)) || strings.Contains(k, "loctamp") {
			delete(st, k)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.s.On {
		return
	}
	for _, d := range []struct {
		key  string
		now  map[string]string
		what string
	}{{"startup", st, "Startup item"}, {"accounts", us, "User account"}} {
		add, gone, ch, old := a.diff(d.key, d.now)
		for _, k := range add {
			a.add(Event{Kind: kStart, Title: d.what + " added", Info: detail(k, d.now[k]), Look: true})
		}
		for _, k := range gone {
			a.add(Event{Kind: kStart, Title: d.what + " removed", Info: detail(k, old[k])})
		}
		for _, k := range ch {
			a.add(Event{Kind: kStart, Title: d.what + " changed", Info: detail(k, d.now[k]), Look: true})
		}
	}
	a.save()
}

func detail(k, v string) string {
	if v == "" || strings.HasPrefix(v, "#") { // "#" marks a fingerprint of the contents
		return k
	}
	return k + "\n" + v
}

// ---- files ----

type fileInfo struct{ S, M int64 }

const maxFiles = 200000

func loadFiles(p string) map[string]fileInfo {
	var m map[string]fileInfo
	if b, err := os.ReadFile(p); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

// scan returns every file it can see, and the folders it could not read.
func scan(roots []string, skip string) (map[string]fileInfo, []string) {
	out, blind := map[string]fileInfo{}, []string{}
	for _, root := range roots {
		root = filepath.Clean(root)
		if _, err := os.Stat(root); err != nil {
			blind = append(blind, root)
			continue
		}
		filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				blind = append(blind, p)
				if d != nil && d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.IsDir() {
				n := d.Name()
				if p != root && (strings.HasPrefix(n, ".") || n == "node_modules" || n == "__pycache__") || p == skip {
					return fs.SkipDir
				}
				return nil
			}
			if len(out) >= maxFiles {
				return fs.SkipAll
			}
			if i, err := d.Info(); err == nil && i.Mode().IsRegular() {
				out[p] = fileInfo{i.Size(), i.ModTime().UnixMilli()}
			}
			return nil
		})
	}
	return out, blind
}

func sensitive(p string) bool {
	l := strings.ToLower(filepath.ToSlash(p))
	return strings.Contains(l, "/.ssh/") || strings.HasSuffix(l, "/etc/hosts") || strings.HasSuffix(l, "/etc/passwd") ||
		strings.HasSuffix(l, "/etc/group") || strings.HasPrefix(l, "/etc/sudoers") || strings.HasPrefix(l, "/etc/ssh/")
}

func (a *App) fileCheck(old map[string]fileInfo, roots []string, savedir string) map[string]fileInfo {
	now, blind := scan(roots, a.dir)
	b, _ := json.Marshal(now)
	if old == nil { // first look: nothing to compare with yet
		writeFile(a.path("files.json"), b)
		return now
	}
	var ev []Event
	inRoots := func(p string) bool {
		for _, r := range roots {
			if within(p, filepath.Clean(r)) {
				return true
			}
		}
		return false
	}
	for p, n := range now {
		o, had := old[p]
		if had && o == n || filepath.Dir(p) == filepath.Clean(savedir) && strings.HasPrefix(filepath.Base(p), "loctamp-") {
			continue
		}
		where := filepath.Base(p) + "\nFolder: " + filepath.Dir(p) + "\nModified: " + stamp(n.M)
		if had {
			ev = append(ev, Event{Kind: kFiles, Title: "File modified", Info: where + fmt.Sprintf("\nSize: %d to %d bytes", o.S, n.S), Look: sensitive(p)})
		} else {
			ev = append(ev, Event{Kind: kFiles, Title: "File added", Info: where + fmt.Sprintf("\nSize: %d bytes", n.S), Look: sensitive(p)})
		}
	}
	if len(now) < maxFiles {
	next:
		for p, o := range old {
			if _, ok := now[p]; ok || !inRoots(p) {
				continue
			}
			for _, x := range blind {
				if within(p, x) { // could not look there, so don't claim it was deleted
					now[p] = o
					continue next
				}
			}
			ev = append(ev, Event{Kind: kFiles, Title: "File deleted", Info: filepath.Base(p) + fmt.Sprintf("\nFolder: %s\nSize was: %d bytes\nLast modified: %s", filepath.Dir(p), o.S, stamp(o.M)), Look: sensitive(p) || strings.HasPrefix(filepath.Base(p), "loctamp-")})
		}
	}
	sort.SliceStable(ev, func(i, j int) bool { return ev[i].Look && !ev[j].Look })
	a.mu.Lock()
	for i, e := range ev {
		if i == 200 {
			a.add(Event{Kind: kFiles, Title: "Many files changed", Info: fmt.Sprintf("%d more files changed at about the same time and are not listed.", len(ev)-200), Look: true})
			break
		}
		a.add(e)
	}
	a.mu.Unlock()
	if len(ev) > 0 {
		b, _ = json.Marshal(now)
	}
	writeFile(a.path("files.json"), b)
	return now
}

func within(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimRight(dir, `/\`)+string(filepath.Separator))
}
