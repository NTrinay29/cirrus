//go:build android && !notailscale

package tunnel

// Only compiled into the Android build (GOOS=android). Lets the embedded
// Tailscale node work when the binary runs as a plain executable inside
// an Android app: network interface discovery, DNS without
// /etc/resolv.conf, and Android's system CA roots.
import _ "tailscale.com/feature/androidbin"
