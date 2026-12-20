package setup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
