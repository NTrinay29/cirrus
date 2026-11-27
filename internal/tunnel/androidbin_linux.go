//go:build linux && !notailscale

package tunnel

// Makes the embedded node work when the binary runs inside the Android
// app. Android binaries are GOOS=linux; this is inert on regular Linux.
import _ "tailscale.com/feature/androidbin"
