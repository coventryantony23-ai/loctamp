package main

import "testing"

func TestWindowsEvents(t *testing.T) {
	ev := func(id, typ, ip, at string) string {
		return `<Event xmlns='http://schemas.microsoft.com/win/2004/08/events/event'><System><EventID>` + id + `</EventID><TimeCreated SystemTime='` + at + `'/></System><EventData><Data Name='TargetUserName'>ann</Data><Data Name='LogonType'>` + typ + `</Data><Data Name='IpAddress'>` + ip + `</Data></EventData></Event>` + "\r\n"
	}
	l, err := parseEvents(ev("4625", "2", "127.0.0.1", "2027-01-01T10:00:00.1234567Z")+ev("4624", "10", "10.0.0.9", "2027-01-01T10:01:00.1234567Z")+ev("4624", "5", "-", "2027-01-01T10:02:00.1Z")+ev("4624", "3", "-", "2027-01-01T10:02:00.1Z"), 0)
	if err != nil || len(l) != 2 || l[0].Title != "Wrong password or failed sign-in" || !l[1].Look || l[1].Info != "User: ann\nOver remote desktop\nFrom: 10.0.0.9" {
		t.Fatal(l, err)
	}
}

func TestWindowsCalls(t *testing.T) { // must not crash, whatever the computer has
	t.Log("lock", lockState(), "usb", usbDevices(), "gw", gateway(), "arp", arpTable(), "bt", bluetooth(), "users", accounts(), "admin", admin())
	l, c := tcpTable()
	t.Log("tcp", l, c, "apps", installedApps(), "startup", len(startupItems()), "processes", processes(), "os", osName(), "auto", autostartOn())
	if len(processes()) == 0 {
		t.Error("no processes")
	}
}
