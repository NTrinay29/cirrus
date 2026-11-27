// Package autostart registers Cirrus to launch at login on desktop
// platforms, and keeps the computer from idle-sleeping while it runs.
package autostart

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// Enable makes the current executable start at login with --background.
func Enable() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	switch runtime.GOOS {
	case "windows":
		val := fmt.Sprintf(`"%s" --background`, exe)
		return exec.Command("reg", "add", `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`,
			"/v", "Cirrus", "/t", "REG_SZ", "/d", val, "/f").Run()
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir := filepath.Join(home, "Library", "LaunchAgents")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>app.cirrus</string>
  <key>ProgramArguments</key>
  <array><string>%s</string><string>--background</string></array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>
  <key>ProcessType</key><string>Background</string>
</dict>
</plist>
`, xmlEscape(exe))
		return os.WriteFile(filepath.Join(dir, "app.cirrus.plist"), []byte(plist), 0o644)
	case "linux":
		if os.Getenv("ANDROID_ROOT") != "" {
			return nil // the Android app handles boot itself
		}
		cfg, err := os.UserConfigDir()
		if err != nil {
			return err
		}
		dir := filepath.Join(cfg, "autostart")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		desktop := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Cirrus\nExec=\"%s\" --background\nX-GNOME-Autostart-enabled=true\n", exe)
		return os.WriteFile(filepath.Join(dir, "cirrus.desktop"), []byte(desktop), 0o644)
	}
	return nil
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

// OpenBrowser opens url in the default browser.
func OpenBrowser(url string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
	case "darwin":
		return exec.Command("open", url).Start()
	default:
		return exec.Command("xdg-open", url).Start()
	}
}
