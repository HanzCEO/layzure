package setup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/HanzCEO/layzure/internal/assistant"
	"golang.org/x/crypto/bcrypt"
)

type State struct {
	Step           int    `json:"step"`
	Domain         string `json:"domain,omitempty"`
	Mailbox        string `json:"mailbox,omitempty"`
	Address        string `json:"address,omitempty"`
	Host           string `json:"host,omitempty"`
	IP             string `json:"ip,omitempty"`
	Mode           string `json:"mode,omitempty"`
	DKIMRecord     string `json:"dkimRecord,omitempty"`
	TestAddress    string `json:"testAddress,omitempty"`
	RelayHost      string `json:"relayHost,omitempty"`
	RelayPort      string `json:"relayPort,omitempty"`
	Selector       string `json:"selector,omitempty"`
	ProbeSent      bool   `json:"probeSent"`
	ProbeSeen      bool   `json:"probeSeen"`
	MailOnline     bool   `json:"mailOnline"`
	ManagedWebmail bool   `json:"managedWebmail,omitempty"`
	CertExpiry     string `json:"certExpiry,omitempty"`
}

type Identity struct {
	Domain   string
	Mailbox  string
	Password string
}

type Relay struct {
	Host     string
	Port     string
	Username string
	Password string
	Selector string
}

type savedState struct {
	State
	Hash          string           `json:"hash"`
	RelayUsername string           `json:"relayUsername"`
	RelayPassword string           `json:"relayPassword"`
	Probe         string           `json:"probe"`
	LastProbe     time.Time        `json:"lastProbe"`
	LastCertbot   time.Time        `json:"lastCertbot"`
	Agent         assistant.Config `json:"agent,omitzero"`
}

type Manager struct {
	mu        sync.Mutex
	dir       string
	runtime   string
	state     savedState
	dns       *net.Resolver
	cert      *Certificates
	domainsMu sync.Mutex
	domains   domainState
}

func Open(dir, runtime string, cert *Certificates) (*Manager, error) {
	for _, path := range []string{dir, runtime, filepath.Join(runtime, "config")} {
		if err := os.MkdirAll(path, 0700); err != nil {
			return nil, err
		}
	}
	manager := &Manager{
		dir: dir, runtime: runtime, cert: cert,
		dns: &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, network, "1.1.1.1:53")
			},
		},
	}
	data, err := os.ReadFile(filepath.Join(dir, "setup.json"))
	if err == nil {
		err = json.Unmarshal(data, &manager.state)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	ready, err := os.ReadFile(filepath.Join(runtime, "ready"))
	if err == nil && manager.state.Step == 3 && string(ready) == manager.state.Host {
		next := manager.state
		next.Step = 4
		next.Hash, next.RelayPassword, next.RelayUsername = "", "", ""
		if err := manager.save(next); err != nil {
			return nil, err
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	data, err = os.ReadFile(filepath.Join(dir, "domains.json"))
	if err == nil {
		err = json.Unmarshal(data, &manager.domains)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	return manager, nil
}

func writeFile(dir, name string, data []byte) error {
	return writeFileMode(dir, name, data, 0600)
}

func writeFileMode(dir, name string, data []byte, mode os.FileMode) error {
	file, err := os.CreateTemp(dir, ".layzure-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if err := file.Chmod(mode); err != nil {
		file.Close()
		return err
	}
	_, writeErr := file.Write(data)
	if err := errors.Join(writeErr, file.Close()); err != nil {
		return err
	}
	return os.Rename(file.Name(), filepath.Join(dir, name))
}

func (m *Manager) save(next savedState) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := writeFile(m.dir, "setup.json", data); err != nil {
		return errors.New("Could not save setup. Check that Layzure has room on disk and try again.")
	}
	m.state = next
	return nil
}

func (m *Manager) SetupComplete() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.Step == 4
}

func (m *Manager) ManagedWebmailHost() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.ManagedWebmail && m.state.Step >= 3 {
		return m.state.Host
	}
	return ""
}

func (m *Manager) EnableManagedWebmail(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 3 {
		return errors.New("Complete the domain and outgoing mail checks first.")
	}
	if m.state.ManagedWebmail && m.cert.Expiry(m.state.Host) != "" {
		return nil
	}
	if time.Since(m.state.LastCertbot) < 30*time.Second {
		return errors.New("Wait at least 30 seconds before requesting another certificate.")
	}
	next := m.state
	next.LastCertbot = time.Now()
	if err := m.save(next); err != nil {
		return err
	}
	if err := m.checkNetwork(ctx, next.State); err != nil {
		return err
	}
	if err := m.cert.EnsureCertbot(ctx, next.Host); err != nil {
		log.Printf("enable webmail certificate for %s: %v", next.Host, err)
		return errors.New("Certbot could not issue the certificate. Check that public TCP port 80 reaches Layzure and that the domain allows certificates from Let’s Encrypt.")
	}
	next.ManagedWebmail = true
	return m.save(next)
}

func (m *Manager) ensureCertificate(ctx context.Context, state State) error {
	if state.ManagedWebmail {
		return m.cert.EnsureCertbot(ctx, state.Host)
	}
	return m.cert.Ensure(ctx, state.Host)
}

const mailHealthWindow = 45 * time.Second

// mailOnline reads the heartbeat the mail container's healthcheck refreshes in
// the shared runtime volume. A TCP dial to the IMAP port would be logged by
// Dovecot as an aborted login, so liveness stays on the filesystem.
func (m *Manager) mailOnline() bool {
	info, err := os.Stat(filepath.Join(m.runtime, "health"))
	return err == nil && !info.IsDir() && time.Since(info.ModTime()) < mailHealthWindow
}

func (m *Manager) Status() State {
	m.mu.Lock()
	defer m.mu.Unlock()
	state := m.state.State
	if state.Step == 3 {
		state.ProbeSeen = m.probeSeen()
		if state.Mode == "direct" {
			state.TestAddress = m.state.Probe
		}
	}
	if state.Step >= 3 {
		state.CertExpiry = m.cert.Expiry(state.Host)
	}
	if state.Step == 4 {
		state.MailOnline = m.mailOnline()
	}
	return state
}

var (
	dnsLabel  = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
	localPart = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9._-]{0,62}[a-z0-9])?$`)
)

func validHostname(name string) bool {
	if len(name) > 253 || !strings.Contains(name, ".") || net.ParseIP(name) != nil {
		return false
	}
	for _, label := range strings.Split(name, ".") {
		if !dnsLabel.MatchString(label) {
			return false
		}
	}
	return true
}

func normalizedDNS(value string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(value)), ".")
}

func validateIdentity(domain, mailbox string) error {
	if !validHostname(domain) || len(domain) > 248 {
		return errors.New("Enter a domain you own, such as example.com.")
	}
	if !localPart.MatchString(mailbox) || strings.Contains(mailbox, "..") || strings.HasPrefix(mailbox, "layzure-check-") {
		return errors.New("Choose a mailbox name with letters, digits, dots, underscores or hyphens.")
	}
	return nil
}

func hashPassword(password string) (string, error) {
	if len(password) < 12 || len(password) > 72 || strings.ContainsRune(password, 0) {
		return "", errors.New("Use a mailbox password between 12 and 72 bytes long.")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), 12)
	if err != nil {
		return "", errors.New("Could not secure the mailbox password.")
	}
	return "{BLF-CRYPT}" + string(hash), nil
}

func (m *Manager) SetIdentity(input Identity) error {
	domain := normalizedDNS(input.Domain)
	mailbox := strings.ToLower(strings.TrimSpace(input.Mailbox))
	if err := validateIdentity(domain, mailbox); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step > 1 {
		return errors.New("The mailbox identity is already set.")
	}
	hash, err := hashPassword(input.Password)
	if err != nil {
		return err
	}
	return m.save(savedState{State: State{
		Step: 1, Domain: domain, Mailbox: mailbox, Address: mailbox + "@" + domain, Host: "mail." + domain,
	}, Hash: hash})
}

func (m *Manager) Back() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step == 0 || m.state.Step == 4 {
		return errors.New("This setup step cannot be changed.")
	}
	next := m.state
	next.Step--
	if next.Step < 3 {
		next.Probe = ""
		next.ProbeSent = false
		next.LastProbe = time.Time{}
		next.RelayPassword = ""
		next.RelayUsername = ""
		if err := os.Remove(filepath.Join(m.runtime, "probe")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return m.save(next)
}

func (m *Manager) probeSeen() bool {
	seen, err := os.ReadFile(filepath.Join(m.runtime, "seen"))
	return err == nil && m.state.Probe != "" && string(seen) == m.state.Probe
}

func (m *Manager) SendProbe(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 3 {
		return errors.New("Complete the domain and outgoing mail checks first.")
	}
	if m.probeSeen() || (m.state.Mode == "direct" && m.state.Probe != "" && m.cert.Expiry(m.state.Host) != "") {
		return nil
	}
	if time.Since(m.state.LastProbe) < 30*time.Second {
		return errors.New("Wait 30 seconds before trying again. Test mail can take a few minutes to arrive.")
	}
	next := m.state
	next.LastProbe = time.Now()
	if err := m.save(next); err != nil {
		return err
	}
	if err := m.ensureCertificate(ctx, next.State); err != nil {
		log.Printf("certificate for %s: %v", m.state.Host, err)
		return errors.New("The certificate authority could not verify your server. Check that the mail hostname points here and that public TCP port 80 serves the certificate challenge. Wait a minute before retrying.")
	}

	if next.Probe == "" {
		token := make([]byte, 16)
		if _, err := rand.Read(token); err != nil {
			return err
		}
		next.Probe = "layzure-check-" + hex.EncodeToString(token) + "@" + next.Domain
	}
	if err := writeFile(m.runtime, "probe", []byte(next.Probe)); err != nil {
		return err
	}
	if err := m.save(next); err != nil {
		return err
	}
	if next.Mode == "direct" {
		return nil
	}
	relay := Relay{Host: next.RelayHost, Port: next.RelayPort, Username: next.RelayUsername, Password: next.RelayPassword}
	message := fmt.Sprintf("From: %s\r\nTo: %s\r\nDate: %s\r\nMessage-ID: <%s>\r\nSubject: Layzure connection test\r\n\r\nThis one-time message checks your incoming mail connection.\r\n",
		next.Address, next.Probe, time.Now().Format(time.RFC1123Z), next.Probe)
	if err := useRelay(ctx, relay, func(client relayClient) error {
		return sendMessage(client, next.Address, next.Probe, message)
	}); err != nil {
		return err
	}
	next.ProbeSent = true
	return m.save(next)
}

func (m *Manager) Activate(ctx context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 3 || !m.probeSeen() {
		return errors.New("Wait until Layzure receives the test message before starting mail.")
	}
	if m.cert.Expiry(m.state.Host) == "" {
		return errors.New("A valid mail certificate is required. Prepare the connection test again.")
	}
	if err := m.checkNetwork(ctx, m.state.State); err != nil {
		return err
	}
	next := m.state
	files := map[string]string{
		"postfix-accounts.cf": next.Address + "|" + next.Hash + "\n",
		"postfix-virtual.cf":  "",
	}
	if next.Mode == "direct" {
		if err := m.checkDirectDNS(ctx, next.State); err != nil {
			return err
		}
		if err := m.stageSigningKey(next.State); err != nil {
			return err
		}
		files["postfix-main.cf"] = "relayhost =\ninet_protocols = ipv4\nsmtp_tls_security_level = may\n"
		if err := os.Remove(filepath.Join(m.runtime, "config", "postfix-sasl-password.cf")); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	} else {
		if err := m.checkAuthentication(ctx, next.Domain, next.Selector); err != nil {
			return err
		}
		relayHost := "[" + next.RelayHost + "]:" + next.RelayPort
		files["postfix-sasl-password.cf"] = relayHost + "\t" + next.RelayUsername + ":" + next.RelayPassword + "\n"
		files["postfix-main.cf"] = "relayhost = " + relayHost + "\nsmtp_tls_security_level = secure\nsmtp_tls_secure_cert_match = nexthop\nsmtp_tls_CAfile = /etc/ssl/certs/ca-certificates.crt\n"
	}

	if next.Mailbox != "postmaster" {
		files["postfix-virtual.cf"] = "postmaster@" + next.Domain + " " + next.Address + "\n"
	}
	for name, contents := range files {
		if err := writeFile(filepath.Join(m.runtime, "config"), name, []byte(contents)); err != nil {
			return err
		}
	}
	next.Step = 4
	if err := writeFile(m.runtime, "ready", []byte(next.Host)); err != nil {
		return err
	}
	next.Hash, next.RelayPassword, next.RelayUsername = "", "", ""
	m.state = next
	return m.save(next)
}

func (m *Manager) Renew(ctx context.Context) {
	ticker := time.NewTicker(6 * time.Hour)
	defer ticker.Stop()
	for {
		m.mu.Lock()
		state := m.state.State
		m.mu.Unlock()
		if state.Step == 4 {
			renewal, cancel := context.WithTimeout(ctx, 90*time.Second)
			if err := m.ensureCertificate(renewal, state); err != nil {
				log.Printf("automatic certificate renewal: %v", err)
			}
			cancel()
		}
		select {
		case <-ticker.C:
		case <-ctx.Done():
			return
		}
	}
}
