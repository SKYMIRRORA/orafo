//go:build ignore

// Explicit local acceptance helper. Never prints private key or token material.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"time"
)

func main() {
	if len(os.Args) != 3 {
		panic("usage: local-pki.go ABS_OUTPUT_DIR RENDERER_IMAGE_ID")
	}
	root := os.Args[1]
	image := os.Args[2]
	if !filepath.IsAbs(root) || len(image) != 71 {
		panic("invalid local configuration")
	}
	if e := os.MkdirAll(root, 0700); e != nil {
		panic(e)
	}
	if _, e := os.Stat(filepath.Join(root, "token")); e == nil {
		panic("dedicated credentials already exist; refusing replacement")
	}
	now := time.Now()
	pub, key, _ := ed25519.GenerateKey(rand.Reader)
	serial := func() *big.Int { n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128)); return n }
	ca := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: "ORAFO dedicated webread local acceptance CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(7 * 24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature}
	caDER, e := x509.CreateCertificate(rand.Reader, ca, ca, pub, key)
	if e != nil {
		panic(e)
	}
	write := func(name string, b []byte) {
		if e := os.WriteFile(filepath.Join(root, name), b, 0600); e != nil {
			panic(e)
		}
	}
	write("ca.crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
	for _, role := range []string{"server", "client"} {
		p, k, _ := ed25519.GenerateKey(rand.Reader)
		c := &x509.Certificate{SerialNumber: serial(), Subject: pkix.Name{CommonName: "orafo-webread-" + role}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(7 * 24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
		if role == "server" {
			c.DNSNames = []string{"orafo-webread-20261021", "localhost"}
			c.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
			c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		} else {
			c.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
		}
		der, e := x509.CreateCertificate(rand.Reader, c, ca, p, key)
		if e != nil {
			panic(e)
		}
		pk, _ := x509.MarshalPKCS8PrivateKey(k)
		write(role+".crt", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
		write(role+".key", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: pk}))
	}
	token := make([]byte, 32)
	_, _ = rand.Read(token)
	secret := hex.EncodeToString(token)
	write("token", []byte(secret))
	digest := sha256.Sum256([]byte("web-read-v1\npublic-get-v1\n" + image + "\ndocker-none-readonly-cap0-uid1000-js0-v1"))
	config := map[string]string{"ORAFO_WEB_READ_URL": "https://orafo-webread-20261021:8816", "ORAFO_WEB_READ_TOKEN": secret, "ORAFO_WEB_READ_PROFILE_DIGEST": hex.EncodeToString(digest[:]), "ORAFO_WEB_READ_CA_FILE": "/webread-auth/ca.crt", "ORAFO_WEB_READ_CERT_FILE": "/webread-auth/client.crt", "ORAFO_WEB_READ_KEY_FILE": "/webread-auth/client.key"}
	b, _ := json.MarshalIndent(config, "", "  ")
	write("client-linux-private.json", b)
	fmt.Println("dedicated CA/server/client/token created; profile=" + config["ORAFO_WEB_READ_PROFILE_DIGEST"])
}
