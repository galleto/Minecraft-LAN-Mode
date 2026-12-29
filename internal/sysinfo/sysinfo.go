// Package sysinfo consulta la memoria del equipo para proponer cuanta usar.
package sysinfo

const fallbackMB = 4096 // si el sistema no responde, se asume un equipo modesto

// MemoryMB devuelve la memoria total del equipo.
func MemoryMB() int {
	if n := memoryMB(); n > 0 {
		return n
	}
	return fallbackMB
}

// ServerRAM devuelve el maximo y lo recomendado para un servidor, dejando
// memoria para el sistema y el propio juego.
func ServerRAM(totalMB int) (maxMB, recommendedMB int) {
	maxMB = max(1024, (totalMB-1536)/512*512)
	recommendedMB = min(maxMB, max(1024, min(4096, totalMB/3/512*512)))
	return
}
