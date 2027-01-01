//go:build !windows

package awake

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
)

func command() *exec.Cmd {
	if runtime.GOOS == "darwin" {
		return exec.Command("caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	}
	return exec.Command("systemd-inhibit", "--what=idle:sleep", "--who=CraftEnCasa", "--why=Minecraft", "--mode=block", "cat")
}

func hold() func() {
	c := command()
	c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	in, err := c.StdinPipe() // en Linux, al cerrarse esto "cat" termina y suelta el equipo
	if err != nil || c.Start() != nil {
		return func() {}
	}
	gone := make(chan struct{})
	go func() { c.Wait(); close(gone) }()
	return func() {
		in.Close()
		if runtime.GOOS == "darwin" {
			c.Process.Kill()
		}
		<-gone
	}
}
