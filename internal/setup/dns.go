package setup

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
)

type DNSRecordStatus string

const (
	dnsVerified         DNSRecordStatus = "verified"
	dnsMissing          DNSRecordStatus = "missing"
	dnsMismatch         DNSRecordStatus = "mismatch"
	dnsDuplicate        DNSRecordStatus = "duplicate"
	dnsUnavailable      DNSRecordStatus = "unavailable"
	dnsSelectorRequired DNSRecordStatus = "selector-required"
)

type DomainDNSChecks struct {
	MX    DNSRecordStatus `json:"mx"`
	SPF   DNSRecordStatus `json:"spf"`
	DKIM  DNSRecordStatus `json:"dkim"`
	DMARC DNSRecordStatus `json:"dmarc"`
}

func (c DomainDNSChecks) verified() bool {
	return c.MX == dnsVerified && c.SPF == dnsVerified && c.DKIM == dnsVerified && c.DMARC == dnsVerified
}

func recordStatus(err error, present, matches bool) DNSRecordStatus {
	if err != nil {
		var dnsErr *net.DNSError
		if errors.As(err, &dnsErr) && dnsErr.IsNotFound {
			return dnsMissing
		}
		return dnsUnavailable
	}
	if !present {
		return dnsMissing
	}
	if !matches {
		return dnsMismatch
	}
	return dnsVerified
}

func (m *Manager) mxStatus(ctx context.Context, domain, host string) DNSRecordStatus {
	records, err := m.dns.LookupMX(ctx, domain+".")
	return recordStatus(err, len(records) > 0, len(records) == 1 && normalizedDNS(records[0].Host) == host)
}

func (m *Manager) spfStatus(ctx context.Context, domain string, ip netip.Addr) DNSRecordStatus {
	records, err := m.dns.LookupTXT(ctx, domain+".")
	count := 0
	var policy string
	for _, record := range records {
		version, _, _ := strings.Cut(record, " ")
		if strings.EqualFold(version, "v=spf1") {
			count++
			policy = record
		}
	}
	if err == nil && count > 1 {
		return dnsDuplicate
	}
	return recordStatus(err, count == 1, !ip.IsValid() || spfAuthorizesAddress(policy, ip))
}

func (m *Manager) directDKIMStatus(ctx context.Context, domain, expectedRecord string) DNSRecordStatus {
	records, err := m.dns.LookupTXT(ctx, directSelector+"._domainkey."+domain+".")
	expected := dkimPublicValue(expectedRecord)
	return recordStatus(err, len(records) > 0, len(records) == 1 && expected != "" && dkimPublicValue(records[0]) == expected)
}

func (m *Manager) relayDKIMStatus(ctx context.Context, domain, selector string) DNSRecordStatus {
	records, err := m.dns.LookupTXT(ctx, selector+"._domainkey."+domain+".")
	return recordStatus(err, len(records) > 0, slices.ContainsFunc(records, func(record string) bool {
		return dkimPublicValue(record) != ""
	}))
}

func (m *Manager) dmarcStatus(ctx context.Context, domain string) DNSRecordStatus {
	records, err := m.dns.LookupTXT(ctx, "_dmarc."+domain+".")
	count := countRecord(records, "v=DMARC1;")
	matches := count == 1 && slices.ContainsFunc(records, func(record string) bool {
		if !strings.HasPrefix(strings.TrimSpace(record), "v=DMARC1;") {
			return false
		}
		for field := range strings.SplitSeq(record, ";") {
			if slices.Contains([]string{"p=none", "p=quarantine", "p=reject"}, strings.TrimSpace(field)) {
				return true
			}
		}
		return false
	})
	return recordStatus(err, count > 0, matches)
}
