//go:build linux

package awake

import (
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestHold(t *testing.T) {
	held := func() bool {
		b, _ := exec.Command("systemd-inhibit", "--list", "--no-pager").Output()
		return strings.Contains(string(b), "CraftEnCasa")
	}
	release := Hold()
	on := false
	for range 20 {
		if on = held(); on {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	release()
	release() // dos veces no es un problema
	if !on {
		t.Skip("este sistema no deja pedirlo")
	}
	for range 200 { // el sistema tarda un momento en enterarse
		if !held() {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("la PC ya no se podría suspender")
}
