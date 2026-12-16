# Layzure

## Assumptions and decisions

- **Personal mail on a machine you control.** The first release assumes one mailbox and one owner. The home machine or VPS holds the mailbox, even when an outside relay delivers outgoing messages.
- **Setup involves other providers.** The owner can change the domain’s DNS and can adjust the network or ask the host for help. The wizard pauses at each step and waits for an actual test email before starting mail service. A successful install alone says little about whether other mail servers can reach it.
- **Home networks and VPSes have different constraints.** Inbound mail assumes a publicly reachable IPv4 path. Direct sending is available when outbound SMTP and reverse DNS are in place. An outbound relay is optional for networks that need it.
- **Administration is private.** Setup assumes an operator has access to the host and stays on its private interface. The server hosts webmail separately over HTTPS so the owner can sign in to the same mailbox from different devices. For a new installation, the wizard can use Certbot to obtain and renew a single certificate for webmail and mail. Hosts with an existing HTTPS proxy can keep certificate management at the proxy.
- **Installation should take one command.** Docker Compose is the current packaging choice. We use an established SMTP and IMAP stack so Layzure can focus on setup and mailbox management. A single packaged executable remains a goal.
- **The owner chooses where inference runs.** Agent saves its OpenAI-compatible connection in Layzure's server settings. It sends the selected message when asked and leaves the reply in the composer for review.
- **Community plugins run as trusted code.** The private dashboard manages server packages and their updates. Packages can extend the browser UI, handle server requests, run on a schedule, and act on individual messages. See [Developing plugins](PLUGINS.md).
- **The default appearance is deliberately neutral.** We chose shadcn and self-hosted Questrial as the baseline. Light and dark modes are first-class, and theme plugins let users change the look without editing the app.
