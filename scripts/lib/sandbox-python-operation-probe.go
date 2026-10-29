// Build as a standalone file with the official Go container, CGO_ENABLED=0.
// It runs inside the dedicated API test container and only reads one original
// operation using that container's existing mTLS identity. No secrets, report
// payloads, program text or output bytes are written to stdout.
package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"time"
)

func main() {
	if len(os.Args) != 2 || !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`).MatchString(os.Args[1]) {
		os.Exit(2)
	}
	const prefix = "ORAFO_PYTHON_SANDBOX_"
	ca, err := os.ReadFile(os.Getenv(prefix + "CA_FILE"))
	if err != nil {
		os.Exit(3)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca) {
		os.Exit(3)
	}
	cert, err := tls.LoadX509KeyPair(os.Getenv(prefix+"CERT_FILE"), os.Getenv(prefix+"KEY_FILE"))
	if err != nil {
		os.Exit(3)
	}
	client := http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: roots, Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS13,
	}}}
	req, err := http.NewRequest("GET", os.Getenv(prefix+"URL")+"/v1/operations/"+os.Args[1], nil)
	if err != nil {
		os.Exit(3)
	}
	req.Header.Set("Authorization", "Bearer "+os.Getenv(prefix+"TOKEN"))
	res, err := client.Do(req)
	if err != nil {
		fmt.Println(`{"probeError":"tls_or_transport"}`)
		os.Exit(4)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		fmt.Println(`{"state":"missing"}`)
		return
	}
	if res.StatusCode != http.StatusOK {
		fmt.Println(`{"probeError":"http_rejected"}`)
		os.Exit(4)
	}
	var result struct {
		OperationID       string `json:"operationId"`
		RequestHash       string `json:"requestHash"`
		State             string `json:"state"`
		ProfileDigest     string `json:"profileDigest"`
		Sealed            bool   `json:"sealed"`
		TerminationProven bool   `json:"terminationProven"`
		ErrorCode         string `json:"errorCode,omitempty"`
	}
	if json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&result) != nil {
		os.Exit(5)
	}
	json.NewEncoder(os.Stdout).Encode(result)
}
