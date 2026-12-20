package setup

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"golang.org/x/net/dns/dnsmessage"
)

func TestAdditionalDomainProvisioningPreservesExistingMail(t *testing.T) {
	dir, runtime := t.TempDir(), t.TempDir()
	if err := writeFile(dir, "setup.json", []byte(`{"step":4,"domain":"primary.test","address":"hi@primary.test","host":"mail.primary.test","mode":"direct"}`)); err != nil {
		t.Fatal(err)
	}
	m, err := Open(dir, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if host, address, ok := m.MailAccount(""); !ok || host != "mail.primary.test" || address != "hi@primary.test" {
		t.Fatalf("upgraded primary account resolves to %s %s %v", host, address, ok)
	}
	if err := m.StartDomain("primary.test", "second"); err == nil {
		t.Fatal("allowed onboarding a domain already on this host")
	}
	if err := m.StartDomain(" Secondary.Test. ", " Hanz "); err != nil {
		t.Fatal(err)
	}
	draft := m.Domains().Draft
	if draft.Address != "hanz@secondary.test" || draft.DKIMRecord == "" {
		t.Fatalf("unexpected domain draft: %+v", draft)
	}
	if err := m.ProvisionDomain("second-test-password"); err == nil {
		t.Fatal("provisioned a mailbox before DNS verification")
	}
	if err := m.VerifyDomain(context.Background(), "second-test-password"); err == nil {
		t.Fatal("verified a mailbox before provisioning")
	}

	config := filepath.Join(runtime, "config")
	keys := filepath.Join(config, "layzure-dkim")
	if err := os.Mkdir(keys, 0750); err != nil {
		t.Fatal(err)
	}
	const firstAccount = "hi@primary.test|{BLF-CRYPT}primary-hash\n"
	const firstAlias = "postmaster@primary.test hi@primary.test\n"
	if err := writeFile(config, "postfix-accounts.cf", []byte(firstAccount)); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(config, "postfix-virtual.cf", []byte(firstAlias)); err != nil {
		t.Fatal(err)
	}
	draft.Phase = "password"
	if err := m.saveDomains(domainState{Domains: Domains{Draft: draft}}); err != nil {
		t.Fatal(err)
	}

	// Simulate interruption after the account file was updated but before saving the test phase.
	const password = "second-test-password"
	hash, err := hashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	pending := m.domains
	pending.Hash = hash
	if err := m.saveDomains(pending); err != nil {
		t.Fatal(err)
	}
	wantAccounts := firstAccount + draft.Address + "|" + hash + "\n"
	if err := writeFile(config, "postfix-accounts.cf", []byte(wantAccounts)); err != nil {
		t.Fatal(err)
	}

	m, err = Open(dir, runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.ProvisionDomain("wrong-test-password"); err == nil {
		t.Fatal("replaced a pending mailbox's password")
	}
	if err := m.ProvisionDomain(password); err != nil {
		t.Fatal(err)
	}
	if got := m.Domains().Draft; got.Phase != "test" || !strings.HasPrefix(got.TestSubject, "Layzure test ") {
		t.Fatalf("missing persisted delivery test: %+v", got)
	}
	if _, _, ok := m.MailAccount(draft.Address); ok {
		t.Fatal("exposed a mailbox whose delivery test is pending")
	}
	for file, want := range map[string]string{
		"postfix-accounts.cf": wantAccounts,
		"postfix-virtual.cf":  firstAlias + "postmaster@secondary.test hanz@secondary.test\n",
	} {
		data, err := os.ReadFile(filepath.Join(config, file))
		if err != nil || string(data) != want {
			t.Fatalf("%s changed unexpectedly: %v", file, err)
		}
	}
	staged, err := os.ReadFile(filepath.Join(keys, "secondary.test.private"))
	if err != nil {
		t.Fatal(err)
	}
	if value, err := publicDKIM(staged); err != nil || value != dkimPublicValue(draft.DKIMRecord) {
		t.Fatal("staged signing key differs from the advertised key")
	}
}

func TestDomainDNSReportsEveryRecordAndAllowsRetry(t *testing.T) {
	m, err := Open(t.TempDir(), t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	m.state.State = State{Step: 4, Mode: "direct", Host: "mail.primary.test", IP: "203.0.113.12"}
	draft := &DomainDraft{
		HostedDomain: HostedDomain{Domain: "secondary.test", Address: "hi@secondary.test"},
		Phase:        "dns",
		DKIMRecord:   "v=DKIM1; p=fixture-key",
	}
	m.domains.Draft = draft
	var zoneVersion atomic.Int32
	m.dns = testDomainResolver(t, &zoneVersion)

	if err := m.CheckDomainDNS(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if got := m.Domains().Draft; got.Phase != "dns" || got.DNS == nil ||
		*got.DNS != (DomainDNSChecks{MX: dnsVerified, SPF: dnsMismatch, DKIM: dnsVerified, DMARC: dnsMissing}) {
		t.Fatalf("unexpected mixed DNS results: %+v", got)
	}

	reopened, err := Open(m.dir, m.runtime, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := reopened.Domains().Draft; got.DNS == nil || got.DNS.SPF != dnsMismatch {
		t.Fatalf("DNS results were lost when resuming: %+v", got)
	}
	if err := m.ProvisionDomain("fixture-password"); err == nil {
		t.Fatal("allowed provisioning with incomplete DNS")
	}

	zoneVersion.Store(1)
	if err := m.CheckDomainDNS(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if got := m.Domains().Draft; got.Phase != "dns" || got.DNS == nil ||
		*got.DNS != (DomainDNSChecks{MX: dnsVerified, SPF: dnsDuplicate, DKIM: dnsVerified, DMARC: dnsVerified}) {
		t.Fatalf("duplicate SPF was not reported distinctly: %+v (%+v)", got, got.DNS)
	}

	zoneVersion.Store(2)
	if err := m.CheckDomainDNS(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if got := m.Domains().Draft; got.Phase != "password" || got.DNS == nil || !got.DNS.verified() {
		t.Fatalf("did not advance after rechecking DNS: %+v", got)
	}
}

func testDomainResolver(t *testing.T, zoneVersion *atomic.Int32) *net.Resolver {
	t.Helper()
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	go func() {
		buf := make([]byte, 4096)
		for {
			n, peer, err := conn.ReadFrom(buf)
			if err != nil {
				return
			}
			var query dnsmessage.Message
			if err := query.Unpack(buf[:n]); err != nil || len(query.Questions) != 1 {
				continue
			}
			q := query.Questions[0]
			response := dnsmessage.Message{
				Header:    dnsmessage.Header{ID: query.ID, Response: true, RecursionAvailable: true},
				Questions: query.Questions,
			}
			var body dnsmessage.ResourceBody
			switch {
			case q.Type == dnsmessage.TypeMX && q.Name.String() == "secondary.test.":
				body = &dnsmessage.MXResource{Pref: 10, MX: dnsmessage.MustNewName("mail.primary.test.")}
			case q.Type == dnsmessage.TypeTXT && q.Name.String() == "secondary.test.":
				spf := "v=spf1 ip4:203.0.113.13 -all"
				if zoneVersion.Load() > 0 {
					spf = "v=spf1 ip4:203.0.113.12 include:amazonses.com ~all"
				}
				body = &dnsmessage.TXTResource{TXT: []string{spf}}
			case q.Type == dnsmessage.TypeTXT && q.Name.String() == "layzure._domainkey.secondary.test.":
				body = &dnsmessage.TXTResource{TXT: []string{"v=DKIM1; p=fixture-key"}}
			case q.Type == dnsmessage.TypeTXT && q.Name.String() == "_dmarc.secondary.test." && zoneVersion.Load() > 0:
				body = &dnsmessage.TXTResource{TXT: []string{"v=DMARC1; p=none"}}
			default:
				response.Header.RCode = dnsmessage.RCodeNameError
			}
			if body != nil {
				header := dnsmessage.ResourceHeader{Name: q.Name, Class: dnsmessage.ClassINET, TTL: 60}
				response.Answers = []dnsmessage.Resource{{Header: header, Body: body}}
				if q.Type == dnsmessage.TypeTXT && q.Name.String() == "secondary.test." {
					response.Answers = append(response.Answers, dnsmessage.Resource{Header: header, Body: &dnsmessage.TXTResource{TXT: []string{"site-verification=fixture"}}})
					if zoneVersion.Load() == 1 {
						response.Answers = append(response.Answers, dnsmessage.Resource{Header: header, Body: &dnsmessage.TXTResource{TXT: []string{"v=spf1 include:amazonses.com ~all"}}})
					}
				}
			}
			data, err := response.Pack()
			if err == nil {
				conn.WriteTo(data, peer)
			}
		}
	}()
	return &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "udp4", conn.LocalAddr().String())
		},
	}
}
