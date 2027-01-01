package main

import "testing"

func TestLinuxParsing(t *testing.T) {
	if a, p := hexAddr("0100A8C0:0016"); a.String() != "192.168.0.1" || p != 22 {
		t.Error(a, p)
	}
	if a, _ := hexAddr("0000000000000000FFFF00000500A8C0:0016"); a.String() != "192.168.0.5" {
		t.Error(a)
	}
	if s := parseNmcli("no:Other\nyes:My\\:Home\n"); s != "My:Home" {
		t.Error(s)
	}
	for _, c := range [][3]string{
		{"sshd", "Failed password for invalid user bob from 10.0.0.9 port 5 ssh2", "Wrong password over SSH"},
		{"sshd", "Accepted publickey for ann from 10.0.0.9 port 5 ssh2", "Signed in over SSH"},
		{"gdm-password", "pam_unix(gdm-password:auth): authentication failure; logname= uid=0 euid=0 tty= ruser= rhost=  user=ann", "Wrong password entered"},
		{"sudo", "     ann : TTY=pts/0 ; PWD=/ ; USER=root ; COMMAND=/usr/bin/mysql -psecret", "Administrator command run"}} {
		l, ok := parseAuth(c[0], c[1])
		if !ok || l.Title != c[2] {
			t.Error(c[1], l)
		}
		if c[0] == "sudo" && l.Info != "/usr/bin/mysql\nUser: ann" {
			t.Error("kept too much:", l.Info)
		}
	}
}
