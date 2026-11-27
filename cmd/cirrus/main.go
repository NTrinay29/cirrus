// Command cirrus turns the device it runs on into personal cloud storage.
//
// One binary serves the web UI, file API, share links and WebDAV, and
// embeds a Tailscale node so the device is reachable from anywhere.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"cirrus/internal/autostart"
	"cirrus/internal/config"
	"cirrus/internal/server"
	"cirrus/internal/tunnel"
	"cirrus/web"
)

var version = "dev"

func main() {
	var (
		dataDir    = flag.String("data-dir", defaultDataDir(), "where settings and Tailscale state are kept")
		storage    = flag.String("storage", defaultStorage(), "suggested storage folder for first-run setup")
		port       = flag.Int("port", 8080, "local port for the web UI")
		listen     = flag.String("listen", "0.0.0.0", "local address to listen on (0.0.0.0 = whole home network)")
		background = flag.Bool("background", false, "don't open the browser on start")
		platform   = flag.String("platform", runtime.GOOS, "platform name shown in the UI")
	)
	flag.Parse()

	setupLogging(*dataDir)
	log.Printf("Cirrus %s starting (data: %s)", version, *dataDir)

	cfg, err := config.Open(*dataDir)
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ln, actualPort, err := listenLocal(*listen, *port)
	if err != nil {
		// Another copy is already running: just open its dashboard.
		if isCirrus(*port) {
			log.Printf("Cirrus is already running; opening the dashboard")
			if !*background {
				_ = autostart.OpenBrowser(fmt.Sprintf("http://localhost:%d", *port))
			}
			return
		}
		log.Fatalf("listen: %v", err)
	}

	desktop := *platform == "windows" || *platform == "darwin" || *platform == "linux"
	srv := server.New(server.Options{
		Config:         cfg,
		Web:            web.FS,
		Version:        version,
		DefaultStorage: *storage,
		Port:           actualPort,
		Platform:       *platform,
		ThumbDir:       filepath.Join(*dataDir, "thumbs"),
		OnSetupComplete: func() {
			if desktop {
				if err := autostart.Enable(); err != nil {
					log.Printf("autostart: %v", err)
				}
			}
		},
	})

	name := cfg.Get().DeviceName
	if name == "" {
		name, _ = os.Hostname()
	}
	tun := tunnel.New(*dataDir, name, srv, log.Printf)
	srv.SetTunnel(tun)

	st := cfg.Get()
	if cfg.Configured() && st.RemoteEnabled {
		tun.SetPublic(st.PublicEnabled)
		if err := tun.Start(); err != nil {
			log.Printf("remote access: %v", err)
		}
	}
	if desktop {
		autostart.KeepAwake()
	}
	go func() { // purge old Trash items now and then
		for {
			srv.PurgeTrash()
			time.Sleep(6 * time.Hour)
		}
	}()

	httpSrv := &http.Server{
		Handler:           srv,
		ReadHeaderTimeout: 20 * time.Second,
	}
	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()

	url := fmt.Sprintf("http://localhost:%d", actualPort)
	log.Printf("Cirrus is running at %s", url)
	if !*background && (desktop || !cfg.Configured()) && *platform != "android" {
		_ = autostart.OpenBrowser(url)
	}

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig
	log.Printf("shutting down")
	tun.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(ctx)
}

// listenLocal binds the requested port; if it's taken by something that
// isn't Cirrus, it tries the next few ports.
func listenLocal(host string, port int) (net.Listener, int, error) {
	ln, err := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprint(port)))
	if err == nil {
		return ln, port, nil
	}
	if isCirrus(port) {
		return nil, 0, err
	}
	for p := port + 1; p <= port+10; p++ {
		if ln, err2 := net.Listen("tcp", net.JoinHostPort(host, fmt.Sprint(p))); err2 == nil {
			return ln, p, nil
		}
	}
	return nil, 0, err
}

func isCirrus(port int) bool {
	c := http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/state", port))
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return strings.Contains(string(b), `"configured"`)
}

func defaultDataDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "Cirrus")
	}
	return ".cirrus"
}

func defaultStorage() string {
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, "Cirrus")
	}
	return "Cirrus"
}

// setupLogging writes logs to <data-dir>/cirrus.log as well as stderr.
func setupLogging(dataDir string) {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return
	}
	p := filepath.Join(dataDir, "cirrus.log")
	if fi, err := os.Stat(p); err == nil && fi.Size() > 5<<20 {
		_ = os.Rename(p, p+".old")
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	log.SetOutput(io.MultiWriter(os.Stderr, f))
}
