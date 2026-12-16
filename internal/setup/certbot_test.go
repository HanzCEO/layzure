package setup

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCertbotChallengeRequiresActiveHostname(t *testing.T) {
	certs := NewCertificates(t.TempDir(), t.TempDir())
	host := "mail.example.test"
	challenges := filepath.Join(certs.certbotWebroot(), ".well-known", "acme-challenge")
	if err := os.MkdirAll(challenges, 0700); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(challenges, "test-token", []byte("challenge response")); err != nil {
		t.Fatal(err)
	}
	certs.certbotHost.Store(&host)
	for _, test := range []struct {
		host, token string
		status      int
	}{
		{host + ":80", "test-token", 200},
		{"other.example.test", "test-token", 404},
		{host, "../test-token", 404},
		{host, "missing", 404},
	} {
		r := httptest.NewRequest(http.MethodGet, "http://"+test.host+"/.well-known/acme-challenge/"+test.token, nil)
		w := httptest.NewRecorder()
		certs.ServeHTTP(w, r)
		if w.Code != test.status || (w.Code == 200 && w.Body.String() != "challenge response") {
			t.Errorf("%s got %d %q", test.host, w.Code, w.Body.String())
		}
	}
}

func TestCertbotCertificateIsReusedByMailAndWebmail(t *testing.T) {
	root, runtime := t.TempDir(), t.TempDir()
	certs := NewCertificates(root, runtime)
	host := "mail.example.test"
	sum := sha256.Sum256([]byte(host))
	live := filepath.Join(root, "certbot", "live", fmt.Sprintf("layzure-%x", sum[:12]))
	if err := os.MkdirAll(live, 0700); err != nil {
		t.Fatal(err)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		DNSNames:     []string{host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(60 * 24 * time.Hour),
	}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFile(live, "fullchain.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(live, "privkey.pem", pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER})); err != nil {
		t.Fatal(err)
	}
	if err := certs.EnsureCertbot(context.Background(), host); err != nil {
		t.Fatal(err)
	}
	if _, err := certs.GetCertificate(host); err != nil {
		t.Fatal(err)
	}
	if _, err := loadKey(runtime, "privkey.pem"); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(runtime, "privkey.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("private key permissions = %s", info.Mode().Perm())
	}
}
