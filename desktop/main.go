// Loctamp for computers keeps a log of changes on your own Windows or Linux computer.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const version = "1.0"

// run returns the output of a system tool, or "" if it is missing, fails or takes too long.
func run(limit time.Duration, name string, args ...string) (string, error) {
	ctx, stop := context.WithTimeout(context.Background(), limit)
	defer stop()
	c := exec.CommandContext(ctx, name, args...)
	c.Env = append(os.Environ(), "LC_ALL=C")
	hide(c)
	var out, errs bytes.Buffer
	c.Stdout, c.Stderr = &out, &errs
	if err := c.Run(); err != nil {
		return out.String(), fmt.Errorf("%w: %s", err, strings.TrimSpace(errs.String()))
	}
	return out.String(), nil
}

func main() {
	background := flag.Bool("background", false, "start without opening the browser")
	report := flag.Bool("report", false, "print the report and quit")
	data := flag.String("data", "", "folder for the log (for testing)")
	flag.Parse()
	dir := *data
	if dir == "" {
		base, err := os.UserConfigDir()
		if err != nil {
			fmt.Fprintln(os.Stderr, "Loctamp can't find your settings folder:", err)
			os.Exit(1)
		}
		dir = filepath.Join(base, "Loctamp")
	}
	if !*report {
		// Already running? Then just show its window.
		if u, err := os.ReadFile(filepath.Join(dir, "address")); err == nil && alive(string(u)) {
			if !*background {
				show(string(u))
			}
			return
		}
	}
	a, err := openApp(dir)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Loctamp can't open its log:", err)
		os.Exit(1)
	}
	if *report {
		fmt.Print(a.report(false))
		return
	}
	url, err := a.serve()
	if err != nil {
		fmt.Fprintln(os.Stderr, "Loctamp can't start its window:", err)
		os.Exit(1)
	}
	go a.watch()
	if !*background {
		show(url)
	} else if a.wantsSafe(kRec) {
		go notify("Loctamp is logging events in the background.")
	}
	tray(url) // stays here
}

func alive(u string) bool {
	c := http.Client{Timeout: 2 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(u)
	if err != nil {
		return false
	}
	r.Body.Close()
	return r.StatusCode == http.StatusSeeOther && r.Header.Get("X-Loctamp") != ""
}

func show(u string) {
	fmt.Println("Loctamp is running. If your browser doesn't open, go to:\n" + u)
	openURL(u)
}
