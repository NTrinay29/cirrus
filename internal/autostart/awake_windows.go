//go:build windows

package autostart

import (
	"runtime"
	"syscall"
)

// KeepAwake asks Windows not to idle-sleep while Cirrus runs (the screen
// may still turn off). The request is tied to the calling OS thread, so a
// dedicated goroutine locks itself to one thread and stays alive.
func KeepAwake() {
	const (
		esContinuous     = 0x80000000
		esSystemRequired = 0x00000001
	)
	proc := syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")
	go func() {
		runtime.LockOSThread()
		for {
			proc.Call(uintptr(esContinuous | esSystemRequired))
			sleepMinutes(5)
		}
	}()
}
