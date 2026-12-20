package setup

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"net/smtp"
	"slices"
	"strings"
	"time"
)

var (
	carrierNAT  = netip.MustParsePrefix("100.64.0.0/10")
	specialIPv4 = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("192.0.0.0/24"),
		netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.18.0.0/15"),
		netip.MustParsePrefix("198.51.100.0/24"), netip.MustParsePrefix("203.0.113.0/24"),
		netip.MustParsePrefix("240.0.0.0/4"),
	}
)

func (m *Manager) SetNetwork(ctx context.Context, rawIP string) error {
	ip, err := netip.ParseAddr(strings.TrimSpace(rawIP))
	if err != nil || !ip.Is4() || !ip.IsGlobalUnicast() || ip.IsPrivate() || carrierNAT.Contains(ip) ||
		slices.ContainsFunc(specialIPv4, func(prefix netip.Prefix) bool { return prefix.Contains(ip) }) {
		return errors.New("Enter the public IPv4 address shown for your home internet connection. A private or shared address may mean your provider uses CGNAT.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 1 {
		return errors.New("Complete the mailbox step before checking your network.")
	}
	next := m.state
	next.IP = ip.String()
	if err := m.checkNetwork(ctx, next.State); err != nil {
		return err
	}
	next.Step = 2
	return m.save(next)
}

func (m *Manager) checkNetwork(ctx context.Context, state State) error {
	addresses, err := m.dns.LookupNetIP(ctx, "ip", state.Host+".")
	if err != nil || len(addresses) != 1 || addresses[0].String() != state.IP {
		return fmt.Errorf("Public DNS must show exactly one A record for %s pointing to %s. Remove other addresses, including AAAA records, and turn off DNS proxying. DNS changes can take time to appear.", state.Host, state.IP)
	}
	return m.checkMX(ctx, state.Domain, state.Host)
}

func (m *Manager) checkMX(ctx context.Context, domain, host string) error {
	records, err := m.dns.LookupMX(ctx, domain+".")
	if err != nil || len(records) != 1 || normalizedDNS(records[0].Host) != host {
		return fmt.Errorf("Public DNS must show a single MX record for %s pointing to %s. If you already use this domain for email, use a different domain or subdomain to avoid interrupting existing mail.", domain, host)
	}
	return nil
}

func (m *Manager) SetRelay(ctx context.Context, input Relay) error {
	input.Host = normalizedDNS(input.Host)
	input.Selector = normalizedDNS(input.Selector)
	if !validHostname(input.Host) || input.Port != "587" ||
		input.Username == "" || input.Password == "" || strings.ContainsAny(input.Username, ": \t\r\n") ||
		strings.ContainsAny(input.Password, " \t\r\n") {
		return errors.New("Enter your relay hostname and SMTP credentials. This setup uses port 587 with STARTTLS.")
	}
	if !dnsLabel.MatchString(input.Selector) {
		return errors.New("Enter the DKIM selector from your relay provider, such as s1.")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.Step != 2 {
		return errors.New("Complete the home connection step first.")
	}
	if err := m.checkAuthentication(ctx, m.state.Domain, input.Selector); err != nil {
		return err
	}
	if err := useRelay(ctx, input, nil); err != nil {
		return err
	}
	next := m.state
	next.Mode = "relay"
	next.RelayHost = input.Host
	next.RelayPort = input.Port
	next.Selector = input.Selector
	next.RelayUsername = input.Username
	next.RelayPassword = input.Password
	next.Step = 3
	return m.save(next)
}

func (m *Manager) checkAuthentication(ctx context.Context, domain, selector string) error {
	spf, err := m.dns.LookupTXT(ctx, domain+".")
	if err != nil || countRecord(spf, "v=spf1 ") != 1 {
		return fmt.Errorf("Publish the single SPF TXT record your relay provider gives you at %s. Merge its instructions into your existing SPF record if you have one.", domain)
	}
	dkimName := selector + "._domainkey." + domain + "."
	dkim, err := m.dns.LookupTXT(ctx, dkimName)
	if err != nil || !slices.ContainsFunc(dkim, func(record string) bool { return dkimPublicValue(record) != "" }) {
		return fmt.Errorf("Your relay's DKIM key is not visible at %s. Check the TXT value or CNAME target supplied by your provider.", strings.TrimSuffix(dkimName, "."))
	}
	return m.checkDMARC(ctx, domain)
}

func (m *Manager) checkDMARC(ctx context.Context, domain string) error {
	dmarc, err := m.dns.LookupTXT(ctx, "_dmarc."+domain+".")
	if err != nil || countRecord(dmarc, "v=DMARC1;") != 1 || !slices.ContainsFunc(dmarc, func(record string) bool {
		if !strings.HasPrefix(strings.TrimSpace(record), "v=DMARC1;") {
			return false
		}
		for field := range strings.SplitSeq(record, ";") {
			if slices.Contains([]string{"p=none", "p=quarantine", "p=reject"}, strings.TrimSpace(field)) {
				return true
			}
		}
		return false
	}) {
		return fmt.Errorf("Add a DMARC TXT record at _dmarc.%s. For a new domain, use the starter value shown in the wizard.", domain)
	}
	return nil
}

func dkimPublicValue(record string) string {
	for field := range strings.SplitSeq(record, ";") {
		value, found := strings.CutPrefix(strings.TrimSpace(field), "p=")
		if found {
			return strings.Join(strings.Fields(value), "")
		}
	}
	return ""
}

func countRecord(records []string, prefix string) int {
	count := 0
	for _, record := range records {
		if strings.HasPrefix(strings.TrimSpace(record), prefix) {
			count++
		}
	}
	return count
}

type relayClient interface {
	Mail(string) error
	Rcpt(string) error
	Data() (io.WriteCloser, error)
}

func useRelay(ctx context.Context, relay Relay, action func(relayClient) error) error {
	connection, err := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", net.JoinHostPort(relay.Host, relay.Port))
	if err != nil {
		return errors.New("Could not reach the relay on port 587. Check its hostname and your internet connection.")
	}
	defer connection.Close()
	connection.SetDeadline(time.Now().Add(20 * time.Second))
	client, err := smtp.NewClient(connection, relay.Host)
	if err != nil {
		return errors.New("The relay did not answer as an SMTP server.")
	}
	defer client.Close()
	if err := client.StartTLS(&tls.Config{ServerName: relay.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return errors.New("Could not establish a trusted STARTTLS connection to the relay. Check the provider's SMTP hostname and port.")
	}
	if err := client.Auth(smtp.PlainAuth("", relay.Username, relay.Password, relay.Host)); err != nil {
		return errors.New("The relay rejected these credentials. Use the provider's SMTP username and password.")
	}
	if action != nil {
		return action(client)
	}
	return nil
}

func sendMessage(client relayClient, from, to, message string) error {
	if err := client.Mail(from); err != nil {
		return errors.New("The relay did not accept your mailbox address. Verify your sender domain in the relay dashboard.")
	}
	if err := client.Rcpt(to); err != nil {
		return errors.New("The relay refused the test recipient. Check whether your relay is in sandbox mode or restricts recipients.")
	}
	writer, err := client.Data()
	if err != nil {
		return errors.New("The relay did not accept the test message.")
	}
	_, writeErr := io.WriteString(writer, message)
	if errors.Join(writeErr, writer.Close()) != nil {
		return errors.New("The relay did not accept the test message. Check its delivery log.")
	}
	return nil
}
