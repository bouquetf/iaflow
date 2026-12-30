package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"time"
)

type dashMonitor struct {
	Token string
	At    time.Time
}

func (d dashboard) monitor() (dashMonitor, error) {
	var m dashMonitor
	path := filepath.Join(d.dir, "monitor.json")
	if info, err := os.Lstat(path); err == nil && !info.Mode().IsRegular() {
		return m, errors.New("unsafe monitor state")
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err != nil {
		return m, err
	}
	err = json.Unmarshal(data, &m)
	return m, err
}

// The token fences off old monitors after stop or lease expiry. No PID signals.
func (d dashboard) tick(token string, now time.Time, claim bool) (bool, error) {
	active := false
	err := dashLocked(d.dir, func() error {
		m, err := d.monitor()
		if err != nil {
			return err
		}
		if claim {
			if m.Token != "" && now.Sub(m.At) < time.Duration(d.Health*2)*time.Second {
				return nil
			}
		} else if m.Token != token {
			return nil
		}
		active = true
		data, err := json.Marshal(dashMonitor{token, now})
		if err != nil {
			return err
		}
		if err = dashWrite(filepath.Join(d.dir, "monitor.json"), data); err != nil {
			return err
		}
		return d.publish(now)
	})
	return active, err
}

func (d dashboard) watch() error {
	token := rand.Text()
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt)
	defer signal.Stop(signals)
	active, err := d.tick(token, time.Now().UTC(), true)
	if !active {
		if err == nil {
			fmt.Println("Dashboard monitor already running")
		}
		return err
	}
	defer d.release(token)
	if err != nil {
		return err
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	next := time.Now().Add(time.Duration(d.Health) * time.Second)
	for {
		select {
		case <-signals:
			return nil
		case now := <-ticker.C:
			m, err := d.monitor()
			if err != nil {
				return err
			}
			if m.Token != token {
				return nil
			}
			if !now.Before(next) {
				active, err = d.tick(token, now.UTC(), false)
				if err != nil || !active {
					return err
				}
				next = now.Add(time.Duration(d.Health) * time.Second)
			}
		}
	}
}

func (d dashboard) stop() error { return d.release("") }
func (d dashboard) release(token string) error {
	if _, err := os.Stat(d.dir); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return dashLocked(d.dir, func() error {
		if token != "" {
			m, err := d.monitor()
			if err != nil || m.Token != token {
				return err
			}
		}
		if err := dashWrite(filepath.Join(d.dir, "monitor.json"), []byte("{}")); err != nil {
			return err
		}
		return d.publish(time.Now().UTC())
	})
}

func (d dashboard) start() error {
	if d.AutoStart {
		exe, err := os.Executable()
		if err != nil {
			return err
		}
		if err = launchDashboard(exec.Command(exe, "dashboard", "watch")); err != nil {
			return err
		}
	}
	info, err := os.Stdout.Stat()
	if !d.AutoOpen || err != nil || info.Mode()&os.ModeCharDevice == 0 || os.Getenv("CI") != "" {
		return nil
	}
	path := filepath.Join(d.dir, "index.html")
	switch runtime.GOOS {
	case "windows":
		return launchDashboard(exec.Command("explorer.exe", path))
	case "darwin":
		return launchDashboard(exec.Command("open", path))
	default:
		if os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
			return nil
		}
		return launchDashboard(exec.Command("xdg-open", path))
	}
}
func launchDashboard(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
