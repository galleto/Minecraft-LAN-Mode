package sysinfo

import (
	"os/exec"
	"strconv"
	"strings"
)

func memoryMB() int {
	out, err := exec.Command("/usr/sbin/sysctl", "-n", "hw.memsize").Output()
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(strings.TrimSpace(string(out)), 10, 64)
	return int(n >> 20)
}
