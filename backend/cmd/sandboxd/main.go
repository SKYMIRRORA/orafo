// sandboxd is a trusted Linux control service for one configured no-network
// runsc profile. Guest entrypoints are separate explicit command-line modes.
package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"flag"
	"fmt"
	"net"
	"net/http"
	"orafo/internal/sandbox"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

func main() {
	if e := run(); e != nil {
		fmt.Fprintln(os.Stderr, "sandboxd:", sandbox.ErrorCode(e))
		os.Exit(1)
	}
}
func run() error {
	guest := flag.Bool("guest-media-inspect", false, "fixed guest entrypoint; never selected by HTTP")
	pythonGuest := flag.Bool("guest-python-offline", false, "trusted init for offline Python; never runs in daemon mode")
	profileName := flag.String("profile-name", sandbox.Profile, "profile to measure; media digest remains compatible")
	watchdog := flag.Bool("watchdog", false, "trusted bounded cleanup supervisor; never starts a guest")
	operation := flag.String("operation", "", "supervised operation identity")
	deadline := flag.Int64("deadline", 0, "supervised wall deadline")
	parentPID := flag.Int("parent-pid", 0, "supervised daemon pid")
	profile := flag.String("profile", "", "absolute fixed driver profile JSON")
	makeProfile := flag.Bool("make-profile", false, "measure rootfs and runtime only")
	rootfs := flag.String("rootfs", "", "fixed guest rootfs")
	runsc := flag.String("runsc", "", "fixed runsc binary")
	root := flag.String("root", "", "private data directory")
	listen := flag.String("listen", "127.0.0.1:8810", "listen address")
	tokenFile := flag.String("token-file", "", "private service token file; never mounted in guest")
	testLoopback := flag.Bool("test-loopback", false, "explicit local test only; no production HTTP")
	cert := flag.String("tls-cert", "", "server certificate")
	key := flag.String("tls-key", "", "server key")
	ca := flag.String("client-ca", "", "required client CA")
	flag.Parse()
	if *guest {
		return sandbox.RunGuestInspect()
	}
	if *pythonGuest {
		return sandbox.RunGuestPython()
	}
	if *makeProfile {
		var c sandbox.DriverConfig
		var e error
		if *profileName == sandbox.PythonProfile {
			c, e = sandbox.MakePythonProfile(*rootfs, *runsc, *root)
		} else if *profileName == sandbox.Profile {
			c, e = sandbox.MakeProfile(*rootfs, *runsc, *root)
		} else {
			return fmt.Errorf("unsupported profile")
		}
		if e != nil {
			return e
		}
		return json.NewEncoder(os.Stdout).Encode(c)
	}
	if !filepath.IsAbs(*profile) {
		return fmt.Errorf("profile required")
	}
	b, e := os.ReadFile(*profile)
	if e != nil {
		return e
	}
	var cfg sandbox.DriverConfig
	if json.Unmarshal(b, &cfg) != nil {
		return fmt.Errorf("invalid profile")
	}
	if *watchdog {
		return sandbox.RunWatchdog(cfg, *operation, *deadline, *parentPID)
	}
	driver, e := sandbox.NewRunscDriver(cfg)
	if e != nil {
		return e
	}
	j, e := sandbox.OpenJournal(filepath.Join(cfg.Root, "journal"))
	if e != nil {
		return e
	}
	defer j.Close()
	token := os.Getenv("ORAFO_SANDBOX_TOKEN")
	if *tokenFile != "" {
		private, e := os.ReadFile(*tokenFile)
		if e != nil {
			return e
		}
		token = string(private)
	}
	svc, e := sandbox.NewService(j, driver, token)
	if e != nil {
		return e
	}
	server := &http.Server{Addr: *listen, Handler: svc, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 90 * time.Second, WriteTimeout: 90 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
	if *testLoopback {
		host, _, e := net.SplitHostPort(*listen)
		if e != nil || net.ParseIP(host) == nil || !net.ParseIP(host).IsLoopback() || os.Getenv("ORAFO_SANDBOX_TEST_PROFILE") != "true" {
			return fmt.Errorf("test HTTP requires explicit loopback test profile")
		}
	} else {
		if *cert == "" || *key == "" || *ca == "" {
			return fmt.Errorf("mTLS required")
		}
		pem, e := os.ReadFile(*ca)
		if e != nil {
			return e
		}
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM(pem) {
			return fmt.Errorf("client CA invalid")
		}
		server.TLSConfig = &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdown)
		svc.Shutdown(shutdown)
	}()
	fmt.Fprintln(os.Stderr, "sandboxd ready", *listen, "profile", driver.ProfileDigest())
	if *testLoopback {
		e = server.ListenAndServe()
	} else {
		e = server.ListenAndServeTLS(*cert, *key)
	}
	if e == http.ErrServerClosed {
		return nil
	}
	return e
}
