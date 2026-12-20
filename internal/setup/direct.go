package setup

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"net/smtp"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const directSelector = "layzure"

func (m *Manager) PrepareDirect() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 2 {
		return errors.New("Complete the network step before preparing direct delivery.")
	}
	record, err := m.prepareSigningKey(m.state.Domain)
	if err != nil {
		return err
	}
	next := m.state
	next.Mode = "direct"
	next.DKIMRecord = record
	return m.save(next)
}

func (m *Manager) prepareSigningKey(domain string) (string, error) {
	name := "dkim-" + domain + ".pem"
	data, err := os.ReadFile(filepath.Join(m.dir, name))
	if errors.Is(err, os.ErrNotExist) {
		key, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			return "", err
		}
		data = pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
		if err := writeFile(m.dir, name, data); err != nil {
			return "", err
		}
	} else if err != nil {
		return "", err
	}
	publicKey, err := publicDKIM(data)
	if err != nil {
		return "", err
	}
	return "v=DKIM1; k=rsa; p=" + publicKey, nil
}

func publicDKIM(data []byte) (string, error) {
	block, _ := pem.Decode(data)
	if block == nil {
		return "", errors.New("Could not read the mailbox's DKIM signing key.")
	}
	key, err := x509.ParsePKCS1PrivateKey(block.Bytes)
	if err != nil {
		return "", err
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(der), nil
}

func (m *Manager) SetDirect(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 2 || m.state.Mode != "direct" || m.state.DKIMRecord == "" {
		return errors.New("Generate your DKIM record before checking direct delivery.")
	}
	if err := m.checkDirectDNS(ctx, m.state.State); err != nil {
		return err
	}
	if err := m.checkOutgoingSMTP(ctx); err != nil {
		return err
	}
	next := m.state
	next.Step = 3
	next.Selector = directSelector
	next.RelayHost, next.RelayPort = "", ""
	next.RelayUsername, next.RelayPassword = "", ""
	return m.save(next)
}

func (m *Manager) checkDirectDNS(ctx context.Context, state State) error {
	names, err := m.dns.LookupAddr(ctx, state.IP)
	if err != nil || !slices.ContainsFunc(names, func(name string) bool { return normalizedDNS(name) == state.Host }) {
		return fmt.Errorf("In your hosting provider's control panel, set reverse DNS (PTR) for %s to %s. Then wait for it to appear in public DNS.", state.IP, state.Host)
	}
	return m.checkDirectAuthentication(ctx, state)
}

func (m *Manager) checkDirectAuthentication(ctx context.Context, state State) error {
	spf, err := m.dns.LookupTXT(ctx, state.Domain+".")
	ip, _ := netip.ParseAddr(state.IP)
	if err != nil || countRecord(spf, "v=spf1 ") != 1 || !slices.ContainsFunc(spf, func(record string) bool {
		return spfAuthorizesAddress(record, ip)
	}) {
		return fmt.Errorf("Publish one SPF TXT record at %s that authorizes the IPv4 address %s. Add it to your existing SPF record if you have one.", state.Domain, state.IP)
	}
	name := directSelector + "._domainkey." + state.Domain
	dkim, err := m.dns.LookupTXT(ctx, name+".")
	if expected := dkimPublicValue(state.DKIMRecord); err != nil || len(dkim) != 1 || expected == "" || dkimPublicValue(dkim[0]) != expected {
		return fmt.Errorf("Publish the DKIM TXT value shown in the wizard at %s. The public value must match this server's key.", name)
	}
	return m.checkDMARC(ctx, state.Domain)
}

func spfAuthorizesAddress(record string, ip netip.Addr) bool {
	fields := strings.Fields(record)
	if len(fields) < 2 || fields[0] != "v=spf1" {
		return false
	}
	for _, field := range fields[1:] {
		mechanism := strings.TrimLeft(field, "+-~?")
		if mechanism == "all" {
			return false
		}
		value, ok := strings.CutPrefix(mechanism, "ip4:")
		if !ok {
			continue
		}
		if !strings.Contains(value, "/") {
			value += "/32"
		}
		prefix, err := netip.ParsePrefix(value)
		if err == nil && prefix.Contains(ip) {
			return mechanism == field || strings.HasPrefix(field, "+")
		}
	}
	return false
}

func (m *Manager) checkOutgoingSMTP(ctx context.Context) error {
	records, err := m.dns.LookupMX(ctx, "gmail.com.")
	if err == nil {
		for _, record := range records[:min(len(records), 3)] {
			host := strings.TrimSuffix(record.Host, ".")
			connection, err := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, "tcp4", net.JoinHostPort(host, "25"))
			if err != nil {
				continue
			}
			connection.SetDeadline(time.Now().Add(4 * time.Second))
			client, err := smtp.NewClient(connection, host)
			if err == nil {
				client.Close()
				return nil
			}
			connection.Close()
		}
	}
	return errors.New("Layzure could not open an outbound SMTP connection on TCP 25. Ask your internet provider to allow it or use an SMTP relay.")
}

func (m *Manager) stageSigningKey(state State) error {
	return m.writeSigningKey(state.Domain, state.DKIMRecord, filepath.Join(m.runtime, "config"), "layzure-dkim.private", 0600)
}

func (m *Manager) writeSigningKey(domain, record, dir, name string, mode os.FileMode) error {
	key, err := os.ReadFile(filepath.Join(m.dir, "dkim-"+domain+".pem"))
	if err != nil {
		return err
	}
	expected := dkimPublicValue(record)
	publicKey, err := publicDKIM(key)
	if err != nil || expected == "" || expected != publicKey {
		return errors.New("The DKIM signing key does not match the published record.")
	}
	return writeFileMode(dir, name, key, mode)
}
