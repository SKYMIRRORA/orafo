package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"flag"
	"log"
	"net/http"
	"orafo/internal/webread"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	addr := flag.String("listen", "0.0.0.0:8816", "")
	root := flag.String("root", "/state", "")
	image := flag.String("renderer-image", "", "")
	tokenFile := flag.String("token-file", "", "")
	certFile := flag.String("tls-cert", "", "")
	keyFile := flag.String("tls-key", "", "")
	clientCA := flag.String("client-ca", "", "")
	digestOnly := flag.Bool("profile-digest", false, "")
	flag.Parse()
	renderer := &webread.DockerRenderer{Image: *image}
	if *digestOnly {
		log.SetFlags(0)
		log.Print(renderer.Digest())
		return
	}
	token, e := os.ReadFile(*tokenFile)
	if e != nil || len(strings.TrimSpace(string(token))) < 32 {
		log.Fatal("dedicated token unavailable")
	}
	ca, e := os.ReadFile(*clientCA)
	if e != nil {
		log.Fatal("dedicated client CA unavailable")
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(ca) {
		log.Fatal("dedicated CA invalid")
	}
	manager, e := webread.NewManager(*root, &webread.Fetcher{}, renderer)
	if e != nil {
		log.Fatal(e)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	server := &http.Server{Addr: *addr, Handler: webread.Handler(manager, strings.TrimSpace(string(token))), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, TLSConfig: &tls.Config{MinVersion: tls.VersionTLS13, ClientAuth: tls.RequireAndVerifyClientCert, ClientCAs: pool}}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = manager.Shutdown(c)
		_ = server.Shutdown(c)
	}()
	log.Printf("web-read-v1 ready; explicit public GET, offline Docker Chromium, profile=%s", manager.ProfileDigest())
	if e = server.ListenAndServeTLS(*certFile, *keyFile); e != nil && e != http.ErrServerClosed {
		log.Fatal(e)
	}
}
