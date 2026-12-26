# Layzure

## Assumptions and decisions

- **Personal mail on a machine you control.** One owner can host multiple email domains on the same machine, with a separate mailbox and password for each domain. The home machine or VPS holds the mailboxes, even when an outside relay delivers outgoing messages.
- **Setup involves other providers.** The owner can change the domain’s DNS and can adjust the network or ask the host for help. The wizard pauses at each step and waits for an actual test email before starting mail service. A successful install alone says little about whether other mail servers can reach it.
- **Home networks and VPSes have different constraints.** Inbound mail assumes a publicly reachable IPv4 path. Direct sending is available when outbound SMTP and reverse DNS are in place. An outbound relay is optional for networks that need it.
- **Initial server setup is private.** The operator configures the first mailbox from the host. After setup, the owner can add domains from HTTPS webmail by signing in with the first mailbox, or from the private dashboard. Every hosted mailbox can sign in to webmail. For a new installation, the wizard can use Certbot to obtain and renew a single certificate for webmail and mail. Hosts with an existing HTTPS proxy can keep certificate management at the proxy.
- **Installation should take one command.** Docker Compose is the current packaging choice. We use an established SMTP and IMAP stack so Layzure can focus on setup and mailbox management. A single packaged executable remains a goal.
- **The owner chooses where inference runs.** Agent saves its OpenAI-compatible connection in Layzure's server settings. It sends the selected message when asked and leaves the reply in the composer for review.
- **Community plugins run as trusted code.** The private dashboard manages server packages and their updates. Packages can extend the browser UI, handle server requests, run on a schedule, and act on individual messages. See [Developing plugins](PLUGINS.md).
- **The default appearance is deliberately neutral.** We chose shadcn and self-hosted Questrial as the baseline. Light and dark modes are first-class, and theme plugins let users change the look without editing the app.


## Add another email domain

On an existing Docker Compose installation, run `docker compose up -d --build` to update both the app and mail service. Sign in to webmail with your first mailbox and choose **Settings → Domains → Add domain**.

1. Enter your new address, for example `hanz@arilo.id`.
2. Publish the MX and mail authentication records shown in the wizard. If your first mailbox is `hi@hanz.dev`, the MX for `arilo.id` points to `mail.hanz.dev`. For direct sending, Layzure provides a separate DKIM record for the new domain. If you use a relay, authorize the new domain to send with the existing relay credentials and publish the provider’s records.
3. Set the new mailbox password. Send a message from another provider with the subject shown in the wizard, then check for it to finish setup.

Switch mailboxes from the private dashboard or sign in at your existing webmail URL with the full new address and its own password. IMAP and SMTP clients also use the original mail hostname.

## Add another mailbox under a domain

A domain admin can create more addresses under its domain. The owner administers every hosted domain. The mailbox that was created with a domain administers that domain. In webmail, open Settings and then Domains, choose Add mailbox, and set a name and a password. Layzure writes only a password hash to the mail server, so the plain password is never stored or returned.

The new address signs in to webmail, IMAP, and SMTP with its own password. It can send as itself because Layzure enables spoof protection on the mail server.

## Send email from a script

The Settings tab shows the SMTP details for programmatic sending. Use the mail hostname on port 587 with STARTTLS. The username is the full mailbox address and the password is the mailbox password. The same card offers ready examples for Python, Node.js, and curl.

Port 587 is bound to 127.0.0.1 by default. To send from another machine, set LAYZURE_CLIENT_BIND in your environment and allow the port through your firewall. Anyone who can reach the port may attempt to sign in, so keep it behind a firewall and use long mailbox passwords.

Another Compose stack on the same host can send through the `mail` container without publishing the port. Attach that stack's sender container to this stack's network and keep the configured mail hostname. The mail service advertises `${LAYZURE_WEBMAIL_HOST:-mail.layzure.internal}` as a network alias on the Compose network, so the name resolves to the container while STARTTLS still verifies the public certificate. Reach the port by its internal name rather than the host's public address, because Docker's published-port DNAT and bridge isolation drop hairpin traffic from another bridge.
