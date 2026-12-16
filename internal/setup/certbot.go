package setup

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var acmeToken = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)

func (c *Certificates) certbotWebroot() string {
	return filepath.Join(c.root, "certbot-webroot")
}

func (c *Certificates) certbotChallenge(host, token string) ([]byte, error) {
	active := c.certbotHost.Load()
	if active == nil || !strings.EqualFold(*active, host) || !acmeToken.MatchString(token) {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(filepath.Join(c.certbotWebroot(), ".well-known", "acme-challenge", token))
}

// EnsureCertbot uses one certificate for the built-in HTTPS listener and the mail stack.
// Certbot keeps its ACME data separate from the certificate files read by the services.
func (c *Certificates) EnsureCertbot(ctx context.Context, host string) error {
	if !validHostname(host) {
		return errors.New("invalid certificate hostname")
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	config := filepath.Join(c.root, "certbot")
	sum := sha256.Sum256([]byte(host))
	lineage := fmt.Sprintf("layzure-%x", sum[:12])
	live := filepath.Join(config, "live", lineage)
	cert, key, expires, err := readCertbotPair(live, host)
	if err != nil || time.Until(expires) <= 30*24*time.Hour {
		if err := os.MkdirAll(c.certbotWebroot(), 0700); err != nil {
			return err
		}
		c.certbotHost.Store(&host)
		defer c.certbotHost.Store(nil)
		cmd := exec.CommandContext(ctx, "certbot", "certonly",
			"--webroot", "--webroot-path", c.certbotWebroot(),
			"--config-dir", config, "--work-dir", filepath.Join(c.root, "certbot-work"),
			"--logs-dir", filepath.Join(c.root, "certbot-logs"),
			"--cert-name", lineage, "--domains", host,
			"--non-interactive", "--agree-tos", "--register-unsafely-without-email",
			"--key-type", "ecdsa", "--reuse-key", "--keep-until-expiring", "--no-directory-hooks")
		if output, err := cmd.CombinedOutput(); err != nil {
			return fmt.Errorf("certbot failed: %w: %s", err, strings.TrimSpace(string(output)))
		}
		cert, key, expires, err = readCertbotPair(live, host)
		if err != nil {
			return err
		}
	}
	if !time.Now().Before(expires) {
		return errors.New("Certbot certificate is expired")
	}
	// Renewal reuses the key. Replacing only the chain lets both services reload it
	// without a window where a new key and the previous chain are mismatched.
	if err := c.copyCertbotFile("privkey.pem", key); err != nil {
		return err
	}
	return c.copyCertbotFile("fullchain.pem", cert)
}

func readCertbotPair(directory, host string) (cert, key []byte, expiry time.Time, err error) {
	cert, err = os.ReadFile(filepath.Join(directory, "fullchain.pem"))
	if err != nil {
		return
	}
	key, err = os.ReadFile(filepath.Join(directory, "privkey.pem"))
	if err != nil {
		return
	}
	pair, err := tls.X509KeyPair(cert, key)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	if pair.Leaf == nil || pair.Leaf.VerifyHostname(host) != nil || time.Now().Before(pair.Leaf.NotBefore) {
		return nil, nil, time.Time{}, errors.New("Certbot certificate is not usable for this hostname")
	}
	privateKey, ok := pair.PrivateKey.(*ecdsa.PrivateKey)
	if !ok {
		return nil, nil, time.Time{}, errors.New("Certbot did not provide an ECDSA private key")
	}
	der, err := x509.MarshalECPrivateKey(privateKey)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	return cert, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), pair.Leaf.NotAfter, nil
}

func (c *Certificates) copyCertbotFile(name string, data []byte) error {
	current, err := os.ReadFile(filepath.Join(c.runtime, name))
	if err == nil && bytes.Equal(current, data) {
		return nil
	}
	return writeFile(c.runtime, name, data)
}

func (c *Certificates) GetCertificate(host string) (*tls.Certificate, error) {
	pair, err := tls.LoadX509KeyPair(filepath.Join(c.runtime, "fullchain.pem"), filepath.Join(c.runtime, "privkey.pem"))
	if err != nil {
		return nil, err
	}
	if pair.Leaf == nil || pair.Leaf.VerifyHostname(host) != nil ||
		time.Now().Before(pair.Leaf.NotBefore) || !time.Now().Before(pair.Leaf.NotAfter) {
		return nil, errors.New("no valid certificate for this hostname")
	}
	return &pair, nil
}
