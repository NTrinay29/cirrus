//go:build !windows

package autostart

import (
	"os"
	"os/exec"
	"runtime"
	"strconv"
)

// KeepAwake prevents idle sleep on macOS while Cirrus runs (via the
// built-in caffeinate tool, tied to this process's lifetime). On Linux
// desktops and Android it does nothing; the Android app holds its own
// wake lock.
func KeepAwake() {
	if runtime.GOOS != "darwin" {
		return
	}
	cmd := exec.Command("caffeinate", "-i", "-w", strconv.Itoa(os.Getpid()))
	_ = cmd.Start()
}
