package awake

import (
	"runtime"

	"golang.org/x/sys/windows"
)

var setState = windows.NewLazySystemDLL("kernel32.dll").NewProc("SetThreadExecutionState")

const continuous, systemRequired = 0x80000000, 1

// hold: Windows lo apunta a un hilo, asi que ese hilo espera hasta el final.
func hold() func() {
	done := make(chan struct{})
	go func() {
		runtime.LockOSThread() // sin soltarlo: el hilo termina aqui y con el la peticion
		if setState.Find() == nil {
			setState.Call(continuous | systemRequired)
			<-done
			setState.Call(continuous)
		}
	}()
	return func() { close(done) }
}
