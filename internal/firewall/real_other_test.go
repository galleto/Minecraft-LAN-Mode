//go:build !windows

package firewall

import "testing"

func allowForReal(*testing.T, Target) {}
