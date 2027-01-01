package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/netip"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func hide(*exec.Cmd) {}

func read(p string) string { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }

func osDetail() string {
	for _, l := range strings.Split(read("/etc/os-release"), "\n") {
		if v, ok := strings.CutPrefix(l, "PRETTY_NAME="); ok {
			return ", " + strings.Trim(v, `"`)
		}
	}
	return ""
}

func defaultFolders() []string {
	h, _ := os.UserHomeDir()
	var out []string
	for _, d := range []string{h + "/Desktop", h + "/Documents", h + "/Downloads", h + "/Pictures", h + "/.ssh", "/etc"} {
		if _, err := os.Stat(d); err == nil {
			out = append(out, d)
		}
	}
	return out
}

func lockState() string {
	id := os.Getenv("XDG_SESSION_ID")
	if id == "" {
		return ""
	}
	out, err := run(3*time.Second, "loginctl", "show-session", id, "-p", "LockedHint", "--value")
	if err != nil {
		return ""
	}
	if strings.TrimSpace(out) == "yes" {
		return "locked"
	}
	return "unlocked"
}

func usbDevices() map[string]string {
	dirs, err := filepath.Glob("/sys/bus/usb/devices/*")
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, d := range dirs {
		v, p := read(d+"/idVendor"), read(d+"/idProduct")
		if v == "" || read(d+"/bDeviceClass") == "09" { // 09 is a hub
			continue
		}
		name := strings.TrimSpace(read(d+"/manufacturer") + " " + read(d+"/product"))
		if name == "" {
			name = "No name"
		}
		m[strings.TrimRight(v+":"+p+" "+read(d+"/serial")+" on port "+filepath.Base(d), " ")] = name
	}
	return m
}

func hexAddr(s string) (netip.Addr, uint16) {
	h, p, _ := strings.Cut(s, ":")
	b, err := hex.DecodeString(h)
	if err != nil || len(b)%4 != 0 {
		return netip.Addr{}, 0
	}
	for i := 0; i < len(b); i += 4 { // each word is in the computer's own byte order
		binary.BigEndian.PutUint32(b[i:], binary.NativeEndian.Uint32(b[i:]))
	}
	a, _ := netip.AddrFromSlice(b)
	port, _ := strconv.ParseUint(p, 16, 16)
	return a.Unmap(), uint16(port)
}

func tcpTable() (map[uint16]bool, []Conn) {
	listen := map[uint16]bool{}
	var conns []Conn
	for _, f := range []string{"/proc/net/tcp", "/proc/net/tcp6"} {
		for i, l := range strings.Split(read(f), "\n") {
			p := strings.Fields(l)
			if i == 0 || len(p) < 4 {
				continue
			}
			la, lp := hexAddr(p[1])
			ra, _ := hexAddr(p[2])
			if p[3] == "0A" && !la.IsLoopback() {
				listen[lp] = true
			} else if p[3] == "01" {
				conns = append(conns, Conn{LPort: lp, Remote: ra})
			}
		}
	}
	return listen, conns
}

func processName(int) string { return "" } // other people's processes can't be matched without admin rights

func arpTable() map[string]string {
	m := map[string]string{}
	for i, l := range strings.Split(read("/proc/net/arp"), "\n") {
		if p := strings.Fields(l); i > 0 && len(p) >= 4 && p[2] != "0x0" {
			if mac := macClean(p[3]); mac != "" {
				m[p[0]] = mac
			}
		}
	}
	return m
}

func gateway() string {
	for i, l := range strings.Split(read("/proc/net/route"), "\n") {
		if p := strings.Fields(l); i > 0 && len(p) > 2 && p[1] == "00000000" && p[2] != "00000000" {
			a, _ := hexAddr(p[2] + ":0")
			return a.String()
		}
	}
	return ""
}

func parseNmcli(s string) string {
	for _, l := range strings.Split(s, "\n") {
		if v, ok := strings.CutPrefix(l, "yes:"); ok {
			return strings.NewReplacer(`\:`, ":", `\\`, `\`).Replace(v)
		}
	}
	return ""
}

func wifiName() string {
	if out, err := run(5*time.Second, "nmcli", "-t", "-f", "ACTIVE,SSID", "device", "wifi", "list", "--rescan", "no"); err == nil {
		return parseNmcli(out)
	}
	out, _ := run(3*time.Second, "iwgetid", "-r")
	return strings.TrimSpace(out)
}

func bluetooth() map[string]string {
	out, err := run(4*time.Second, "bluetoothctl", "devices", "Connected")
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		if p := strings.SplitN(strings.TrimSpace(l), " ", 3); len(p) == 3 && p[0] == "Device" && len(p[1]) == 17 {
			m[p[1]] = p[2]
		}
	}
	return m
}

func processes() []string {
	var out []string
	l, _ := filepath.Glob("/proc/[0-9]*/comm")
	for _, p := range l {
		out = append(out, read(p))
	}
	return out
}

func sessions() map[string]string {
	out, err := run(3*time.Second, "who")
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, l := range strings.Split(out, "\n") {
		p := strings.Fields(l)
		if len(p) < 4 {
			continue
		}
		from := ""
		if x := p[len(p)-1]; strings.HasPrefix(x, "(") && !strings.HasPrefix(x, "(:") {
			from = strings.Trim(x, "()")
		}
		if from != "" {
			m[p[0]+" on "+p[1]+"\nFrom: "+from] = "remote"
		} else if !strings.HasPrefix(p[1], "pts/") { // your own terminal windows
			m[p[0]+" on "+p[1]] = "here"
		}
	}
	return m
}

func installedApps() map[string]string {
	m := map[string]string{}
	if f, err := os.Open("/var/lib/dpkg/status"); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
		name, ok := "", false
		for sc.Scan() {
			l := sc.Text()
			if v, y := strings.CutPrefix(l, "Package: "); y {
				name, ok = v, false
			} else if v, y := strings.CutPrefix(l, "Status: "); y {
				ok = strings.HasSuffix(v, " installed")
			} else if v, y := strings.CutPrefix(l, "Version: "); y && ok {
				m[name] = v
			}
		}
		if sc.Err() != nil {
			return nil
		}
	} else if out, err := run(20*time.Second, "rpm", "-qa", "--qf", "%{NAME} %{VERSION}-%{RELEASE}\n"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if n, v, y := strings.Cut(l, " "); y {
				m[n] = v
			}
		}
	} else if out, err := run(10*time.Second, "pacman", "-Q"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if n, v, y := strings.Cut(l, " "); y {
				m[n] = v
			}
		}
	}
	for _, g := range []string{"/snap/*", "/var/lib/flatpak/app/*"} {
		l, _ := filepath.Glob(g)
		for _, p := range l {
			if b := filepath.Base(p); b != "bin" && b != "README" {
				m[b+" ("+strings.Split(strings.TrimPrefix(strings.TrimPrefix(p, "/var/lib"), "/"), "/")[0]+")"] = ""
			}
		}
	}
	if len(m) == 0 {
		return nil
	}
	return m
}

func startupItems() map[string]string {
	h, _ := os.UserHomeDir()
	m := map[string]string{}
	for _, g := range []string{h + "/.config/autostart/*", "/etc/xdg/autostart/*", h + "/.config/systemd/user/*", "/etc/systemd/system/*",
		"/etc/cron.d/*", "/etc/cron.hourly/*", "/etc/cron.daily/*", "/etc/cron.weekly/*", "/etc/crontab", "/etc/rc.local", "/etc/ld.so.preload",
		h + "/.bashrc", h + "/.profile", h + "/.bash_profile", h + "/.zshrc", h + "/.ssh/authorized_keys"} {
		l, _ := filepath.Glob(g)
		for _, p := range l {
			if b, err := os.ReadFile(p); err == nil {
				m[p] = fmt.Sprintf("#%x", sha256.Sum256(b))
			} else if i, err := os.Stat(p); err == nil && !i.IsDir() {
				m[p] = "#unreadable"
			}
		}
	}
	return m
}

func accounts() map[string]string {
	b := read("/etc/passwd")
	if b == "" {
		return nil
	}
	admin := map[string]bool{}
	for _, l := range strings.Split(read("/etc/group"), "\n") {
		if p := strings.Split(l, ":"); len(p) == 4 && (p[0] == "sudo" || p[0] == "wheel" || p[0] == "admin") {
			for _, u := range strings.Split(p[3], ",") {
				admin[u] = true
			}
		}
	}
	m := map[string]string{}
	for _, l := range strings.Split(b, "\n") {
		p := strings.Split(l, ":")
		if len(p) < 7 || strings.HasSuffix(p[6], "nologin") || strings.HasSuffix(p[6], "false") || strings.HasSuffix(p[6], "sync") {
			continue
		}
		if p[2] == "0" || admin[p[0]] {
			m[p[0]] = "Administrator"
		} else {
			m[p[0]] = "Ordinary user"
		}
	}
	return m
}

var (
	reFail = regexp.MustCompile(`^Failed (\S+) for (?:invalid user )?(.*) from (\S+) port`)
	reOK   = regexp.MustCompile(`^Accepted (\S+) for (.*) from (\S+) port`)
	rePam  = regexp.MustCompile(`authentication failure;.*?\buser=(\S*)`)
	reSudo = regexp.MustCompile(`^\s*(\S+) : .*COMMAND=(\S+)`)
)

func parseAuth(id, msg string) (Login, bool) {
	if p := reFail.FindStringSubmatch(msg); p != nil {
		return Login{Title: "Wrong password over SSH", Info: "User: " + p[2] + "\nFrom: " + p[3], Look: true}, true
	}
	if p := reOK.FindStringSubmatch(msg); p != nil {
		return Login{Title: "Signed in over SSH", Info: "User: " + p[2] + "\nFrom: " + p[3] + "\nUsing: " + p[1], Look: true}, true
	}
	if strings.HasPrefix(id, "sshd") {
		return Login{}, false // the two lines above already cover it
	}
	if p := rePam.FindStringSubmatch(msg); p != nil {
		return Login{Title: "Wrong password entered", Info: "User: " + p[1] + "\nProgram: " + id, Look: true}, true
	}
	if p := reSudo.FindStringSubmatch(msg); p != nil && id == "sudo" {
		return Login{Title: "Administrator command run", Info: p[2] + "\nUser: " + p[1]}, true // only the program, as the rest can hold secrets
	}
	return Login{}, false
}

func canReadJournal() bool {
	if os.Geteuid() == 0 {
		return true
	}
	g, _ := os.Getgroups()
	for _, id := range g {
		if x, err := user.LookupGroupId(strconv.Itoa(id)); err == nil && (x.Name == "adm" || x.Name == "systemd-journal" || x.Name == "wheel") {
			return true
		}
	}
	return false
}

func loginHistory(since int64) ([]Login, string) {
	need := ""
	if !canReadJournal() {
		need = "To record wrong passwords, open a terminal and run: sudo usermod -aG systemd-journal " + os.Getenv("USER") + "  Then sign out and back in."
	}
	out, err := run(20*time.Second, "journalctl", "-q", "--no-pager", "-o", "json", "--since", "@"+strconv.FormatInt(since/1000, 10), "SYSLOG_FACILITY=4", "SYSLOG_FACILITY=10")
	if err != nil {
		return nil, "Loctamp can't read this computer's sign-in history, so wrong passwords aren't recorded."
	}
	var l []Login
	for _, line := range strings.Split(out, "\n") {
		var j map[string]any
		if json.Unmarshal([]byte(line), &j) != nil {
			continue
		}
		msg, _ := j["MESSAGE"].(string)
		id, _ := j["SYSLOG_IDENTIFIER"].(string)
		t, _ := j["__REALTIME_TIMESTAMP"].(string)
		us, _ := strconv.ParseInt(t, 10, 64)
		if us/1000 <= since {
			continue
		}
		if x, ok := parseAuth(id, msg); ok {
			x.TS = us / 1000
			l = append(l, x)
		}
	}
	return l, need
}

func openURL(u string) {
	if os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != "" {
		exec.Command("xdg-open", u).Start()
	}
}

func notify(s string) { run(5*time.Second, "notify-send", "-a", "Loctamp", "Loctamp", s) }

func tray(string) { select {} }

func desktopFile() string {
	c, _ := os.UserConfigDir()
	return filepath.Join(c, "autostart", "loctamp.desktop")
}

func autostartOn() bool { _, err := os.Stat(desktopFile()); return err == nil }

func setAutostart(on bool) error {
	h, _ := os.UserHomeDir()
	menu := filepath.Join(h, ".local/share/applications/loctamp.desktop")
	if !on {
		os.Remove(menu)
		return os.Remove(desktopFile())
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	q := `"` + strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", `$`, `\\$`, `%`, `%%`).Replace(exe) + `"`
	entry := "[Desktop Entry]\nType=Application\nName=Loctamp\nComment=Log of changes on this computer\nIcon=security-high\nExec=" + q
	for p, arg := range map[string]string{desktopFile(): " -background", menu: ""} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(entry+arg+"\n"), 0o644); err != nil {
			return err
		}
	}
	return nil
}
