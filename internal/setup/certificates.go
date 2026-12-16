package setup

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/crypto/acme"
)

type Certificates struct {
	root        string
	runtime     string
	mu          sync.Mutex
	tokens      sync.Map
	certbotHost atomic.Pointer[string]
}

func NewCertificates(root, runtime string) *Certificates {
	return &Certificates{root: root, runtime: runtime}
}

type httpChallenge struct {
	host string
	body string
}

func (c *Certificates) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	token, found := strings.CutPrefix(r.URL.Path, "/.well-known/acme-challenge/")
	if !found || r.Method != http.MethodGet {
		http.NotFound(w, r)
		return
	}
	host := r.Host
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	if body, err := c.certbotChallenge(host, token); err == nil {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write(body)
		return
	}
	value, ok := c.tokens.Load(token)
	if !ok || !strings.EqualFold(host, value.(httpChallenge).host) {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	fmt.Fprint(w, value.(httpChallenge).body)
}

func (c *Certificates) validUntil(host string) time.Time {
	pair, err := c.GetCertificate(host)
	if err != nil {
		return time.Time{}
	}
	return pair.Leaf.NotAfter
}

func (c *Certificates) Expiry(host string) string {
	expiry := c.validUntil(host)
	if time.Now().Before(expiry) {
		return expiry.UTC().Format(time.RFC3339)
	}
	return ""
}

func (c *Certificates) Ensure(ctx context.Context, host string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Until(c.validUntil(host)) > 30*24*time.Hour {
		return nil
	}
	accountKey, err := loadKey(c.root, "acme-account.pem")
	if err != nil {
		return err
	}
	mailKey, err := loadKey(c.runtime, "privkey.pem")
	if err != nil {
		return err
	}
	client := &acme.Client{Key: accountKey, DirectoryURL: acme.LetsEncryptURL, UserAgent: "Layzure"}
	if _, err := client.Register(ctx, &acme.Account{}, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		return err
	}
	order, err := client.AuthorizeOrder(ctx, acme.DomainIDs(host))
	if err != nil {
		return err
	}
	for _, authURL := range order.AuthzURLs {
		if err := c.authorize(ctx, client, authURL, host); err != nil {
			return err
		}
	}
	if _, err := client.WaitOrder(ctx, order.URI); err != nil {
		return err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{host}}, mailKey)
	if err != nil {
		return err
	}
	chain, _, err := client.CreateOrderCert(ctx, order.FinalizeURL, csr, true)
	if err != nil {
		return err
	}
	var certificate []byte
	for _, der := range chain {
		certificate = append(certificate, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	return writeFile(c.runtime, "fullchain.pem", certificate)
}

func (c *Certificates) authorize(ctx context.Context, client *acme.Client, url, host string) error {
	auth, err := client.GetAuthorization(ctx, url)
	if err != nil || auth.Status == acme.StatusValid {
		return err
	}
	for _, challenge := range auth.Challenges {
		if challenge.Type != "http-01" {
			continue
		}
		body, err := client.HTTP01ChallengeResponse(challenge.Token)
		if err != nil {
			return err
		}
		c.tokens.Store(challenge.Token, httpChallenge{host: host, body: body})
		defer c.tokens.Delete(challenge.Token)
		if _, err := client.Accept(ctx, challenge); err != nil {
			return err
		}
		_, err = client.WaitAuthorization(ctx, url)
		return err
	}
	return errors.New("certificate authority did not offer HTTP validation")
}

func loadKey(directory, name string) (*ecdsa.PrivateKey, error) {
	data, err := os.ReadFile(filepath.Join(directory, name))
	if err == nil {
		block, _ := pem.Decode(data)
		if block == nil {
			return nil, errors.New("invalid certificate key file")
		}
		return x509.ParseECPrivateKey(block.Bytes)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	encoded := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der})
	return key, writeFile(directory, name, encoded)
}
