//go:build !linux

package doorman

// CanWifi: solo se ha comprobado con el servidor de Bedrock para Linux.
const CanWifi = false

func UDPPort(pid, except int) int { return 0 }
