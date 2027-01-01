package main

import (
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func dll(n string) *syscall.LazyDLL {
	return syscall.NewLazyDLL(filepath.Join(os.Getenv("SystemRoot"), "System32", n)) // never from the current folder
}

var (
	iphlp    = dll("iphlpapi.dll")
	cfgmgr   = dll("cfgmgr32.dll")
	wts      = dll("wtsapi32.dll")
	bthprops = dll("bthprops.cpl")
	netapi   = dll("netapi32.dll")
	advapi   = dll("advapi32.dll")
	shell    = dll("shell32.dll")
	user32   = dll("user32.dll")
	kernel   = dll("kernel32.dll")
)

// call returns ok=false when this version of Windows does not have the function.
// The directive below keeps memory in place while Windows uses it. It only works when
// uintptr(unsafe.Pointer(...)) is written directly in the arguments.
//
//go:uintptrescapes
func call(d *syscall.LazyDLL, name string, args ...uintptr) (r uintptr, ok bool) {
	p := d.NewProc(name)
	if p.Find() != nil {
		return 0, false
	}
	r, _, _ = p.Call(args...)
	return r, true
}

func u16(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }

func str(p *uint16) string {
	if p == nil {
		return ""
	}
	n := 0
	for *(*uint16)(unsafe.Add(unsafe.Pointer(p), n*2)) != 0 {
		n++
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n))
}

func hide(c *exec.Cmd) {
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
}

func system(n string) string { return filepath.Join(os.Getenv("SystemRoot"), "System32", n) }

func osDetail() string {
	v := regValues(syscall.HKEY_LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, 0)
	return " (build " + v["CurrentBuild"] + ")"
}

func defaultFolders() []string {
	h, _ := os.UserHomeDir()
	l := []string{h + `\Desktop`, h + `\Documents`, h + `\Downloads`, h + `\Pictures`, h + `\.ssh`, system(`drivers\etc`)}
	if o := os.Getenv("OneDrive"); o != "" {
		l = append(l, o+`\Desktop`, o+`\Documents`)
	}
	var out []string
	for _, d := range l {
		if _, err := os.Stat(d); err == nil {
			out = append(out, d)
		}
	}
	return out
}

// ---- registry ----

const wow32, wow64 = 0x200, 0x100

func regOpen(root syscall.Handle, path string, view uint32) (syscall.Handle, bool) {
	var k syscall.Handle
	return k, syscall.RegOpenKeyEx(root, u16(path), 0, syscall.KEY_READ|view, &k) == nil
}

func regKeys(root syscall.Handle, path string, view uint32) []string {
	k, ok := regOpen(root, path, view)
	if !ok {
		return nil
	}
	defer syscall.RegCloseKey(k)
	var out []string
	for i := uint32(0); ; i++ {
		b := make([]uint16, 256)
		n := uint32(len(b))
		if syscall.RegEnumKeyEx(k, i, &b[0], &n, nil, nil, nil, nil) != nil {
			return out
		}
		out = append(out, syscall.UTF16ToString(b[:n]))
	}
}

// regValues returns text and number values. A nil map means the key can't be read.
func regValues(root syscall.Handle, path string, view uint32) map[string]string {
	k, ok := regOpen(root, path, view)
	if !ok {
		return nil
	}
	defer syscall.RegCloseKey(k)
	m := map[string]string{}
	data := make([]byte, 64*1024)
	for i := uint32(0); ; i++ {
		name := make([]uint16, 16384)
		n, size, typ := uint32(len(name)), uint32(len(data)), uint32(0)
		r, ok := call(advapi, "RegEnumValueW", uintptr(k), uintptr(i), uintptr(unsafe.Pointer(&name[0])), uintptr(unsafe.Pointer(&n)), 0,
			uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)))
		if !ok || r != 0 && r != 234 { // 234: this value is too big, skip it
			return m
		}
		if r == 234 {
			continue
		}
		key := syscall.UTF16ToString(name[:n])
		switch typ {
		case syscall.REG_SZ, syscall.REG_EXPAND_SZ:
			u := make([]uint16, size/2)
			for j := range u {
				u[j] = binary.LittleEndian.Uint16(data[j*2:])
			}
			m[key] = syscall.UTF16ToString(u)
		case syscall.REG_DWORD:
			if size >= 4 {
				m[key] = fmt.Sprint(binary.LittleEndian.Uint32(data))
			}
		}
	}
}

// ---- what is connected ----

func lockState() string {
	var p unsafe.Pointer
	var n uint32
	r, ok := call(wts, "WTSQuerySessionInformationW", 0, uintptr(^uint32(0)), 25, uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&n)))
	if !ok || r == 0 || p == nil {
		return ""
	}
	defer call(wts, "WTSFreeMemory", uintptr(p))
	if n < 20 || *(*uint32)(p) != 1 {
		return ""
	}
	switch *(*int32)(unsafe.Add(p, 16)) {
	case 0:
		return "locked"
	case 1:
		return "unlocked"
	}
	return ""
}

func usbDevices() map[string]string {
	filter := u16("USB")
	var n uint32
	if r, ok := call(cfgmgr, "CM_Get_Device_ID_List_SizeW", uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(filter)), 0x101); !ok || r != 0 {
		return nil
	}
	b := make([]uint16, n+2)
	if r, ok := call(cfgmgr, "CM_Get_Device_ID_ListW", uintptr(unsafe.Pointer(filter)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)), 0x101); !ok || r != 0 {
		return nil
	}
	m := map[string]string{}
	for _, id := range splitZero(b) {
		up := strings.ToUpper(id)
		if !strings.Contains(up, "VID_") || strings.Contains(up, "&MI_") { // MI_ is one part of a device already listed
			continue
		}
		v := regValues(syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Enum\`+id, 0)
		if strings.HasPrefix(strings.ToUpper(v["Service"]), "USBHUB") {
			continue
		}
		name := v["FriendlyName"]
		if name == "" {
			name = v["DeviceDesc"][strings.LastIndex(v["DeviceDesc"], ";")+1:]
		}
		if name == "" {
			name = "No name"
		}
		m[strings.TrimPrefix(id, `USB\`)] = name
	}
	return m
}

func splitZero(b []uint16) []string {
	var out []string
	for s, i := 0, 0; i < len(b); i++ {
		if b[i] == 0 {
			if i == s {
				break
			}
			out = append(out, syscall.UTF16ToString(b[s:i]))
			s = i + 1
		}
	}
	return out
}

// table reads one of the network tables Windows keeps.
func table(get func(buf *byte, size *uint32) (uintptr, bool)) []byte {
	size := uint32(32 * 1024)
	for i := 0; i < 5; i++ {
		b := make([]byte, size+4096)
		size = uint32(len(b))
		r, ok := get(&b[0], &size)
		if ok && r == 0 {
			return b
		}
		if !ok || r != 122 { // 122: the table grew, try again with more room
			return nil
		}
	}
	return nil
}

func tcpTable() (map[uint16]bool, []Conn) {
	listen := map[uint16]bool{}
	var conns []Conn
	le := binary.LittleEndian
	port := func(b []byte) uint16 { return binary.BigEndian.Uint16(b) }
	for _, v6 := range []bool{false, true} {
		af, row := uintptr(2), 24
		if v6 {
			af, row = 23, 56
		}
		b := table(func(buf *byte, size *uint32) (uintptr, bool) {
			return call(iphlp, "GetExtendedTcpTable", uintptr(unsafe.Pointer(buf)), uintptr(unsafe.Pointer(size)), 0, af, 5, 0)
		})
		if b == nil {
			if !v6 {
				return nil, nil
			}
			continue
		}
		for i := 0; i < int(le.Uint32(b)); i++ {
			if 4+(i+1)*row > len(b) {
				break
			}
			r := b[4+i*row:]
			var state uint32
			var la, ra netip.Addr
			var lp uint16
			var pid uint32
			if v6 {
				la, lp = netip.AddrFrom16([16]byte(r[:16])).Unmap(), port(r[20:])
				ra, state, pid = netip.AddrFrom16([16]byte(r[24:40])).Unmap(), le.Uint32(r[48:]), le.Uint32(r[52:])
			} else {
				state, la, lp = le.Uint32(r), netip.AddrFrom4([4]byte(r[4:8])), port(r[8:])
				ra, pid = netip.AddrFrom4([4]byte(r[12:16])), le.Uint32(r[20:])
			}
			if state == 2 && !la.IsLoopback() {
				listen[lp] = true
			} else if state == 5 {
				conns = append(conns, Conn{LPort: lp, Remote: ra, PID: int(pid)})
			}
		}
	}
	return listen, conns
}

func arpTable() map[string]string {
	b := table(func(buf *byte, size *uint32) (uintptr, bool) {
		return call(iphlp, "GetIpNetTable", uintptr(unsafe.Pointer(buf)), uintptr(unsafe.Pointer(size)), 0)
	})
	m := map[string]string{}
	if b == nil {
		return m
	}
	for i := 0; i < int(binary.LittleEndian.Uint32(b)) && 4+(i+1)*24 <= len(b); i++ {
		r := b[4+i*24:]
		if binary.LittleEndian.Uint32(r[4:]) != 6 || binary.LittleEndian.Uint32(r[20:]) == 2 {
			continue
		}
		if mac := macClean(net.HardwareAddr(r[8:14]).String()); mac != "" {
			m[netip.AddrFrom4([4]byte(r[16:20])).String()] = mac
		}
	}
	return m
}

func gateway() string {
	var row [14]uint32
	r, ok := call(iphlp, "GetBestRoute", 0x08080808, 0, uintptr(unsafe.Pointer(&row[0])))
	if !ok || r != 0 || row[3] == 0 {
		return ""
	}
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], row[3])
	return netip.AddrFrom4(b).String()
}

var reSSID = regexp.MustCompile(`(?m)^\s*SSID\s*:\s*(.*?)\s*$`)

func wifiName() string {
	out, _ := run(10*time.Second, system("netsh.exe"), "wlan", "show", "interfaces")
	if p := reSSID.FindStringSubmatch(out); p != nil {
		return p[1]
	}
	return ""
}

type btParams struct {
	Size                                                   uint32
	Authenticated, Remembered, Unknown, Connected, Inquiry int32
	Timeout                                                uint8
	Radio                                                  uintptr
}

type btInfo struct {
	Size                                 uint32
	Address                              uint64
	Class                                uint32
	Connected, Remembered, Authenticated int32
	Seen, Used                           [8]uint16
	Name                                 [248]uint16
}

func bluetooth() map[string]string {
	p := btParams{Connected: 1}
	p.Size = uint32(unsafe.Sizeof(p))
	var d btInfo
	d.Size = uint32(unsafe.Sizeof(d))
	m := map[string]string{}
	h, ok := call(bthprops, "BluetoothFindFirstDevice", uintptr(unsafe.Pointer(&p)), uintptr(unsafe.Pointer(&d)))
	if !ok {
		return nil
	}
	if h == 0 {
		return m
	}
	defer call(bthprops, "BluetoothFindDeviceClose", h)
	for {
		if d.Connected != 0 {
			a := d.Address
			mac := fmt.Sprintf("%02X:%02X:%02X:%02X:%02X:%02X", byte(a>>40), byte(a>>32), byte(a>>24), byte(a>>16), byte(a>>8), byte(a))
			if m[mac] = syscall.UTF16ToString(d.Name[:]); m[mac] == "" {
				m[mac] = "No name"
			}
		}
		if r, _ := call(bthprops, "BluetoothFindNextDevice", h, uintptr(unsafe.Pointer(&d))); r == 0 {
			return m
		}
	}
}

func eachProcess(f func(pid int, name string)) {
	h, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return
	}
	defer syscall.CloseHandle(h)
	var e syscall.ProcessEntry32
	e.Size = uint32(unsafe.Sizeof(e))
	for err = syscall.Process32First(h, &e); err == nil; err = syscall.Process32Next(h, &e) {
		f(int(e.ProcessID), syscall.UTF16ToString(e.ExeFile[:]))
	}
}

func processes() (out []string) {
	eachProcess(func(_ int, n string) { out = append(out, n) })
	return
}

func processName(pid int) (name string) {
	eachProcess(func(p int, n string) {
		if p == pid {
			name = n
		}
	})
	return
}

func sessions() map[string]string { return nil } // the Windows security log covers sign-ins

// ---- programs, startup and accounts ----

func installedApps() map[string]string {
	m := map[string]string{}
	const path = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall`
	for _, r := range []struct {
		k syscall.Handle
		v uint32
	}{{syscall.HKEY_LOCAL_MACHINE, wow64}, {syscall.HKEY_LOCAL_MACHINE, wow32}, {syscall.HKEY_CURRENT_USER, 0}} {
		for _, k := range regKeys(r.k, path, r.v) {
			v := regValues(r.k, path+`\`+k, r.v)
			if v["DisplayName"] != "" && v["SystemComponent"] != "1" {
				m[v["DisplayName"]] = v["DisplayVersion"]
			}
		}
	}
	return m
}

var perUser = regexp.MustCompile(`_[0-9a-f]{4,8}$`)

func startupItems() map[string]string {
	m := map[string]string{}
	for _, r := range []struct {
		n string
		k syscall.Handle
		v uint32
	}{{"All users", syscall.HKEY_LOCAL_MACHINE, wow64}, {"All users (32-bit)", syscall.HKEY_LOCAL_MACHINE, wow32}, {"This user", syscall.HKEY_CURRENT_USER, 0}} {
		for _, p := range []string{"Run", "RunOnce"} {
			for n, v := range regValues(r.k, `SOFTWARE\Microsoft\Windows\CurrentVersion\`+p, r.v) {
				m[r.n+", "+p+": "+n] = v
			}
		}
	}
	for _, d := range []string{os.Getenv("APPDATA"), os.Getenv("ProgramData")} {
		l, _ := filepath.Glob(d + `\Microsoft\Windows\Start Menu\Programs\Startup\*`)
		for _, p := range l {
			if filepath.Base(p) != "desktop.ini" {
				m[p] = ""
			}
		}
	}
	const sv = `SYSTEM\CurrentControlSet\Services`
	for _, k := range regKeys(syscall.HKEY_LOCAL_MACHINE, sv, 0) {
		if perUser.MatchString(k) { // Windows makes new copies of these at every sign-in
			continue
		}
		if v := regValues(syscall.HKEY_LOCAL_MACHINE, sv+`\`+k, 0); v["Start"] == "2" && v["ImagePath"] != "" {
			m["Service: "+k] = v["ImagePath"]
		}
	}
	if out, err := run(60*time.Second, system("schtasks.exe"), "/query", "/fo", "csv", "/nh"); err == nil {
		for _, l := range strings.Split(out, "\n") {
			if n, _, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(l), `"`), `",`); ok && !strings.HasPrefix(n, `\Microsoft\`) {
				m["Scheduled task: "+n] = ""
			}
		}
	}
	return m
}

func accounts() map[string]string {
	var p unsafe.Pointer
	var n, total uint32
	r, ok := call(netapi, "NetUserEnum", 0, 0, 2, uintptr(unsafe.Pointer(&p)), uintptr(^uint32(0)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&total)), 0)
	if !ok || r != 0 || p == nil {
		return nil
	}
	defer call(netapi, "NetApiBufferFree", uintptr(p))
	m := map[string]string{}
	for _, u := range unsafe.Slice((**uint16)(p), n) {
		m[str(u)] = ""
	}
	return m
}

// ---- sign-in history ----

type winEvent struct {
	ID   int `xml:"System>EventID"`
	Time struct {
		At string `xml:"SystemTime,attr"`
	} `xml:"System>TimeCreated"`
	Data []struct {
		Name string `xml:"Name,attr"`
		V    string `xml:",chardata"`
	} `xml:"EventData>Data"`
}

var logonTypes = map[string]string{"2": "at this computer", "3": "over the network", "7": "unlocking this computer", "10": "over remote desktop", "11": "at this computer"}

func parseEvents(s string, since int64) ([]Login, error) {
	var x struct {
		E []winEvent `xml:"Event"`
	}
	if err := xml.Unmarshal([]byte("<all>"+s+"</all>"), &x); err != nil {
		return nil, err
	}
	var out []Login
	for _, e := range x.E {
		t, err := time.Parse(time.RFC3339Nano, e.Time.At)
		if err != nil || t.UnixMilli() <= since {
			continue
		}
		d := map[string]string{}
		for _, v := range e.Data {
			d[v.Name] = strings.TrimSpace(v.V)
		}
		how, ok := logonTypes[d["LogonType"]]
		ip := strings.TrimPrefix(d["IpAddress"], "::ffff:")
		away := ip != "" && ip != "-" && ip != "::1" && !strings.HasPrefix(ip, "127.")
		name := d["TargetUserName"]
		if !ok || e.ID == 4624 && (d["LogonType"] == "3" && !away || d["TargetDomainName"] == "Window Manager" || d["TargetDomainName"] == "Font Driver Host") {
			continue // Windows signing in to itself
		}
		l := Login{TS: t.UnixMilli(), Title: "Someone signed in", Info: "User: " + name + "\n" + strings.ToUpper(how[:1]) + how[1:], Look: away}
		if e.ID == 4625 {
			l.Title, l.Look = "Wrong password or failed sign-in", true
		}
		if away {
			l.Info += "\nFrom: " + ip
		}
		if n := len(out); n > 0 && out[n-1].Title == l.Title && out[n-1].Info == l.Info && l.TS-out[n-1].TS < 2000 {
			continue // Windows writes some sign-ins twice
		}
		out = append(out, l)
	}
	return out, nil
}

func loginHistory(since int64) ([]Login, string) {
	if !admin() {
		return nil, "To record sign-ins and wrong passwords, close Loctamp, then right-click it and choose Run as administrator."
	}
	from := time.UnixMilli(since).UTC().Format("2006-01-02T15:04:05.000Z")
	out, err := run(30*time.Second, system("wevtutil.exe"), "qe", "Security", "/f:xml", "/q:*[System[(EventID=4624 or EventID=4625) and TimeCreated[@SystemTime>'"+from+"']]]")
	if err != nil {
		return nil, "Loctamp can't read the Windows security log, so wrong passwords aren't recorded."
	}
	l, err := parseEvents(out, since)
	if err != nil {
		return nil, "Loctamp couldn't understand the Windows security log, so wrong passwords aren't recorded."
	}
	return l, ""
}

func admin() bool { r, _ := call(shell, "IsUserAnAdmin"); return r != 0 }

// ---- start at sign-in ----

const runKey = `HKCU\SOFTWARE\Microsoft\Windows\CurrentVersion\Run`

func autostartOn() bool {
	if regValues(syscall.HKEY_CURRENT_USER, `SOFTWARE\Microsoft\Windows\CurrentVersion\Run`, 0)["Loctamp"] != "" {
		return true
	}
	_, err := run(10*time.Second, system("schtasks.exe"), "/query", "/tn", "Loctamp")
	return err == nil
}

func setAutostart(on bool) error {
	if !on {
		run(10*time.Second, system("reg.exe"), "delete", runKey, "/v", "Loctamp", "/f")
		run(10*time.Second, system("schtasks.exe"), "/delete", "/tn", "Loctamp", "/f")
		if autostartOn() {
			return errors.New("run Loctamp as administrator to turn this off")
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := `"` + exe + `" -background`
	if admin() { // keeps the rights that wrong passwords need
		_, err = run(15*time.Second, system("schtasks.exe"), "/create", "/tn", "Loctamp", "/tr", cmd, "/sc", "onlogon", "/rl", "highest", "/f")
		return err
	}
	_, err = run(10*time.Second, system("reg.exe"), "add", runKey, "/v", "Loctamp", "/t", "REG_SZ", "/d", cmd, "/f")
	return err
}

// ---- window and icon by the clock ----

func openURL(u string) {
	call(shell, "ShellExecuteW", 0, uintptr(unsafe.Pointer(u16("open"))), uintptr(unsafe.Pointer(u16(u))), 0, 0, 1)
}

type notifyIcon struct {
	Size        uint32
	Wnd         uintptr
	ID          uint32
	Flags       uint32
	Message     uint32
	Icon        uintptr
	Tip         [128]uint16
	State, Mask uint32
	Info        [256]uint16
	Version     uint32
	Title       [64]uint16
	InfoFlags   uint32
	GUID        [16]byte
	BalloonIcon uintptr
}

type wndClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClsExtra, WndExtra                 int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	IconSm                             uintptr
}

type message struct {
	Wnd     uintptr
	Msg     uint32
	W, L    uintptr
	Time    uint32
	X, Y    int32
	Private uint32
}

var notes = make(chan string, 4)

func notify(s string) {
	select {
	case notes <- s:
	default:
	}
}

// tray shows the icon and stays here. The icon is always visible while Loctamp runs.
func tray(url string) {
	runtime.LockOSThread()
	const mTray, mNote = 0x8001, 0x8002
	icon := notifyIcon{ID: 1, Flags: 7, Message: mTray}
	icon.Size = uint32(unsafe.Sizeof(icon))
	icon.Icon, _ = call(user32, "LoadIconW", 0, 32518) // the Windows shield
	copy(icon.Tip[:127], syscall.StringToUTF16("Loctamp: log of changes on this computer"))
	add := func(op uintptr) { call(shell, "Shell_NotifyIconW", op, uintptr(unsafe.Pointer(&icon))) }
	again, _ := call(user32, "RegisterWindowMessageW", uintptr(unsafe.Pointer(u16("TaskbarCreated"))))
	proc := syscall.NewCallback(func(w, msg, wp, lp uintptr) uintptr {
		switch {
		case msg == mTray && (lp&0xffff == 0x202 || lp&0xffff == 0x205): // either mouse button
			openURL(url)
			return 0
		case msg == mNote:
			for len(notes) > 0 {
				icon.Flags = 7 | 16
				icon.Title, icon.Info = [64]uint16{}, [256]uint16{}
				copy(icon.Title[:63], syscall.StringToUTF16("Loctamp"))
				copy(icon.Info[:255], syscall.StringToUTF16(<-notes))
				add(1)
				icon.Flags = 7
			}
			return 0
		case again != 0 && msg == again: // the taskbar restarted
			add(0)
			return 0
		}
		r, _ := call(user32, "DefWindowProcW", w, msg, wp, lp)
		return r
	})
	inst, _ := call(kernel, "GetModuleHandleW", 0)
	name := u16("LoctampTray")
	c := wndClass{Proc: proc, Instance: inst, Name: name}
	c.Size = uint32(unsafe.Sizeof(c))
	call(user32, "RegisterClassExW", uintptr(unsafe.Pointer(&c)))
	w, _ := call(user32, "CreateWindowExW", 0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(u16("Loctamp"))), 0, 0, 0, 0, 0, 0, 0, inst, 0)
	if w == 0 {
		select {} // no icon, but keep logging
	}
	icon.Wnd = w
	add(0)
	go func() {
		for {
			time.Sleep(time.Second)
			if len(notes) > 0 {
				call(user32, "PostMessageW", w, mNote, 0, 0)
			}
		}
	}()
	var m message
	for {
		if r, ok := call(user32, "GetMessageW", uintptr(unsafe.Pointer(&m)), 0, 0, 0); !ok || int32(r) <= 0 {
			select {}
		}
		call(user32, "TranslateMessage", uintptr(unsafe.Pointer(&m)))
		call(user32, "DispatchMessageW", uintptr(unsafe.Pointer(&m)))
	}
}
