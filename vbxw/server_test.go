package vbxw

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := DefaultConfig()
	cfg.Addr = "127.0.0.1:0"
	cfg.Logger = testLogger()
	server, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	server.Router().Get("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	return server
}

func waitForAddr(t *testing.T, server *Server) string {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for server.Addr() == "127.0.0.1:0" {
		if time.Now().After(deadline) {
			t.Fatal("Server wurde nicht rechtzeitig gestartet")
		}
		time.Sleep(5 * time.Millisecond)
	}
	return server.Addr()
}

func TestServerStartShutdown(t *testing.T) {
	server := newTestServer(t)
	if err := server.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	addr := waitForAddr(t, server)

	response, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "ok" {
		t.Fatalf("Antwort = %d %q", response.StatusCode, body)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
}

func TestServerServeStopsOnContext(t *testing.T) {
	server := newTestServer(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- server.Serve(ctx) }()

	addr := waitForAddr(t, server)
	response, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	response.Body.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve wurde nicht beendet")
	}
}

func TestServerCanRestart(t *testing.T) {
	server := newTestServer(t)
	for i := 0; i < 2; i++ {
		if err := server.Start(); err != nil {
			t.Fatalf("Start %d: %v", i, err)
		}
		addr := waitForAddr(t, server)
		response, err := http.Get("http://" + addr + "/")
		if err != nil {
			t.Fatalf("GET %d: %v", i, err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("Status %d = %d", i, response.StatusCode)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if err := server.Shutdown(ctx); err != nil {
			cancel()
			t.Fatalf("Shutdown %d: %v", i, err)
		}
		cancel()
	}
}

func TestServerRecoversPanic(t *testing.T) {
	server := newTestServer(t)
	server.Router().Get("/panik", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("interner Fehler")
	}))
	if err := server.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	addr := waitForAddr(t, server)

	response, err := http.Get("http://" + addr + "/panik")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusInternalServerError {
		t.Errorf("Status = %d, erwartet 500", response.StatusCode)
	}
	if string(body) == "" {
		t.Error("leere Fehlerantwort")
	}
}

func TestServerTLS(t *testing.T) {
	certFile, keyFile := writeTestCertificate(t)
	cfg := DefaultConfig()
	cfg.Addr = "127.0.0.1:0"
	cfg.Logger = testLogger()
	cfg.TLS = TLSConfig{CertFile: certFile, KeyFile: keyFile}
	server, err := New(cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	server.Router().Get("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "sicher")
	}))
	if err := server.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()

	client := &http.Client{Transport: &http.Transport{
		TLSClientConfig: &tls.Config{InsecureSkipVerify: true},
	}}
	response, err := client.Get("https://" + waitForAddr(t, server) + "/")
	if err != nil {
		t.Fatalf("HTTPS GET: %v", err)
	}
	body, _ := io.ReadAll(response.Body)
	response.Body.Close()
	if response.StatusCode != http.StatusOK || string(body) != "sicher" {
		t.Errorf("Antwort = %d %q", response.StatusCode, body)
	}
}

func TestServerUseAfterStartPanics(t *testing.T) {
	server := newTestServer(t)
	if err := server.Start(); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = server.Shutdown(ctx)
	}()
	defer func() {
		if recover() == nil {
			t.Error("Use nach Start wurde ohne Panik akzeptiert")
		}
	}()
	server.Use(LogRequests(testLogger()))
}

func writeTestCertificate(t *testing.T) (certFile, keyFile string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: "localhost"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	certFile = filepath.Join(dir, "cert.pem")
	keyFile = filepath.Join(dir, "key.pem")
	if err := os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		t.Fatal(err)
	}
	return certFile, keyFile
}
