package setup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/HanzCEO/layzure/internal/mailbox"
	"golang.org/x/crypto/bcrypt"
)

type HostedDomain struct {
	Domain  string `json:"domain"`
	Address string `json:"address"`
}

type DomainDraft struct {
	HostedDomain
	Phase       string           `json:"phase"`
	DKIMRecord  string           `json:"dkimRecord,omitempty"`
	Selector    string           `json:"selector,omitempty"`
	TestSubject string           `json:"testSubject,omitempty"`
	DNS         *DomainDNSChecks `json:"dns,omitempty"`
}

type Domains struct {
	Hosted []HostedDomain `json:"hosted"`
	Draft  *DomainDraft   `json:"draft,omitempty"`
}

type domainState struct {
	Domains
	Hash string `json:"hash,omitempty"`
}

func (m *Manager) saveDomains(next domainState) error {
	data, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := writeFile(m.dir, "domains.json", data); err != nil {
		return errors.New("Could not save domain setup. Check the server's storage and try again.")
	}
	m.domains = next
	return nil
}

func (m *Manager) Domains() Domains {
	m.mu.Lock()
	primary := m.state.State
	m.mu.Unlock()

	m.domainsMu.Lock()
	defer m.domainsMu.Unlock()
	view := Domains{Hosted: []HostedDomain{}, Draft: m.domains.Draft}
	if primary.Step == 4 {
		view.Hosted = append(view.Hosted, HostedDomain{Domain: primary.Domain, Address: primary.Address})
		view.Hosted = append(view.Hosted, m.domains.Hosted...)
	}
	return view
}

// MailAccount resolves a hosted address against the single IMAP and SMTP hostname.
func (m *Manager) MailAccount(address string) (host, account string, ok bool) {
	m.mu.Lock()
	primary := m.state.State
	m.mu.Unlock()
	if primary.Step != 4 {
		return "", "", false
	}
	address = strings.ToLower(strings.TrimSpace(address))
	if address == "" || address == primary.Address {
		return primary.Host, primary.Address, true
	}
	m.domainsMu.Lock()
	defer m.domainsMu.Unlock()
	for _, domain := range m.domains.Hosted {
		if domain.Address == address {
			return primary.Host, domain.Address, true
		}
	}
	return "", "", false
}

func (m *Manager) StartDomain(rawDomain, rawMailbox string) error {
	domain := normalizedDNS(rawDomain)
	local := strings.ToLower(strings.TrimSpace(rawMailbox))
	if err := validateIdentity(domain, local); err != nil {
		return err
	}
	m.mu.Lock()
	primary := m.state.State
	m.mu.Unlock()
	if primary.Step != 4 {
		return errors.New("Finish setting up your first mailbox before adding another domain.")
	}
	m.domainsMu.Lock()
	defer m.domainsMu.Unlock()
	if domain == primary.Domain {
		return errors.New("This domain is already hosted on Layzure.")
	}
	for _, hosted := range m.domains.Hosted {
		if domain == hosted.Domain {
			return errors.New("This domain is already hosted on Layzure.")
		}
	}
	if m.domains.Draft != nil {
		return errors.New("Resume the domain setup already in progress.")
	}
	draft := &DomainDraft{HostedDomain: HostedDomain{Domain: domain, Address: local + "@" + domain}, Phase: "dns", Selector: primary.Selector}
	if primary.Mode == "direct" {
		record, err := m.prepareSigningKey(domain)
		if err != nil {
			return err
		}
		draft.DKIMRecord, draft.Selector = record, directSelector
	}
	return m.saveDomains(domainState{Domains: Domains{Hosted: m.domains.Hosted, Draft: draft}})
}

func (m *Manager) DiscardDomain() error {
	m.domainsMu.Lock()
	defer m.domainsMu.Unlock()
	if m.domains.Draft == nil {
		return nil
	}
	if m.domains.Draft.Phase == "test" || m.domains.Hash != "" {
		return errors.New("This mailbox has been prepared. Resume setup to finish verifying it.")
	}
	return m.saveDomains(domainState{Domains: Domains{Hosted: m.domains.Hosted}})
}

func (m *Manager) CheckDomainDNS(ctx context.Context, selector string) error {
	m.mu.Lock()
	primary := m.state.State
	m.mu.Unlock()
	m.domainsMu.Lock()
	current := m.domains.Draft
	m.domainsMu.Unlock()
	if current == nil || (current.Phase != "dns" && current.Phase != "password") {
		return errors.New("Start adding a domain before checking its DNS records.")
	}
	next := *current
	direct := primary.Mode == "direct"
	if !direct {
		next.Selector = normalizedDNS(selector)
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	checks := &DomainDNSChecks{}
	var group sync.WaitGroup
	group.Go(func() { checks.MX = m.mxStatus(ctx, next.Domain, primary.Host) })
	group.Go(func() {
		ip, _ := netip.ParseAddr(primary.IP)
		if direct && !ip.Is4() {
			checks.SPF = dnsUnavailable
			return
		}
		if !direct {
			ip = netip.Addr{}
		}
		checks.SPF = m.spfStatus(ctx, next.Domain, ip)
	})
	group.Go(func() {
		switch {
		case direct:
			checks.DKIM = m.directDKIMStatus(ctx, next.Domain, next.DKIMRecord)
		case !dnsLabel.MatchString(next.Selector):
			checks.DKIM = dnsSelectorRequired
		default:
			checks.DKIM = m.relayDKIMStatus(ctx, next.Domain, next.Selector)
		}
	})
	group.Go(func() { checks.DMARC = m.dmarcStatus(ctx, next.Domain) })
	group.Wait()
	next.DNS = checks
	next.Phase = "dns"
	if checks.verified() {
		next.Phase = "password"
	}
	m.domainsMu.Lock()
	defer m.domainsMu.Unlock()
	if m.domains.Draft != current {
		return errors.New("Domain setup changed. Open it again and retry.")
	}
	state := m.domains
	state.Draft = &next
	return m.saveDomains(state)
}

func (m *Manager) ProvisionDomain(password string) error {
	m.domainsMu.Lock()
	defer m.domainsMu.Unlock()
	current := m.domains.Draft
	if current == nil || current.Phase != "password" {
		return errors.New("Check the domain's DNS records before preparing the mailbox.")
	}
	config := filepath.Join(m.runtime, "config")
	if current.DKIMRecord != "" {
		keys := filepath.Join(config, "layzure-dkim")
		if _, err := os.Stat(keys); err != nil {
			return errors.New("The mail service has not prepared its signing directory. Update and start both Layzure containers, then retry.")
		}
		if err := m.writeSigningKey(current.Domain, current.DKIMRecord, keys, current.Domain+".private", 0640); err != nil {
			return err
		}
	}

	next := m.domains
	if next.Hash == "" {
		hash, err := hashPassword(password)
		if err != nil {
			return err
		}
		if err := ensureMailEntry(config, "postfix-accounts.cf", "|", current.Address, "", true); err != nil {
			return err
		}
		next.Hash = hash
		if err := m.saveDomains(next); err != nil {
			return err
		}
	} else if bcrypt.CompareHashAndPassword([]byte(strings.TrimPrefix(next.Hash, "{BLF-CRYPT}")), []byte(password)) != nil {
		return errors.New("Enter the mailbox password you chose when preparing this domain.")
	}

	if current.Address != "postmaster@"+current.Domain {
		if err := ensureMailEntry(config, "postfix-virtual.cf", " ", "postmaster@"+current.Domain, current.Address, false); err != nil {
			return err
		}
	}
	if err := ensureMailEntry(config, "postfix-accounts.cf", "|", current.Address, next.Hash, false); err != nil {
		return err
	}
	probe := make([]byte, 12)
	if _, err := rand.Read(probe); err != nil {
		return err
	}
	draft := *current
	draft.Phase = "test"
	draft.TestSubject = "Layzure test " + hex.EncodeToString(probe)
	next.Draft, next.Hash = &draft, ""
	return m.saveDomains(next)
}

func ensureMailEntry(dir, name, separator, key, value string, checkOnly bool) error {
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	for line := range strings.SplitSeq(string(data), "\n") {
		entry, found := strings.CutPrefix(line, key+separator)
		if separator == " " {
			fields := strings.Fields(line)
			found = len(fields) > 0 && strings.EqualFold(fields[0], key)
			if len(fields) == 2 {
				entry = fields[1]
			}
		}
		if found {
			if !checkOnly && entry == value {
				return nil
			}
			return fmt.Errorf("%s already has a mail configuration entry. Review the mail server configuration before retrying.", key)
		}
	}
	if checkOnly {
		return nil
	}
	prefix := strings.TrimRight(string(data), "\n")
	if prefix != "" {
		prefix += "\n"
	}
	return writeFile(dir, name, []byte(prefix+key+separator+value+"\n"))
}

func (m *Manager) VerifyDomain(ctx context.Context, password string) error {
	m.mu.Lock()
	host := m.state.Host
	m.mu.Unlock()
	m.domainsMu.Lock()
	current := m.domains.Draft
	m.domainsMu.Unlock()
	if current == nil || current.Phase != "test" {
		return errors.New("Prepare the mailbox before checking for its test message.")
	}
	inbox, err := mailbox.List(ctx, host, current.Address, password, "inbox", current.TestSubject, 0)
	if err != nil {
		return err
	}
	for _, message := range inbox.Messages {
		if strings.TrimSpace(message.Subject) == current.TestSubject {
			m.domainsMu.Lock()
			defer m.domainsMu.Unlock()
			if m.domains.Draft != current {
				return errors.New("Domain setup changed. Return to Domains to see its current status.")
			}
			hosted := append([]HostedDomain(nil), m.domains.Hosted...)
			hosted = append(hosted, current.HostedDomain)
			return m.saveDomains(domainState{Domains: Domains{Hosted: hosted}})
		}
	}
	return errors.New("The test message has not arrived yet. Check the subject and the sending mailbox for a bounce, then try again.")
}
