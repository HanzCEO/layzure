# Layzure

Layzure guides you through hosting a personal email address on a computer you control. It keeps your mailbox on your machine and can deliver outbound mail directly or through an SMTP relay. The inbox runs locally in your browser. You can connect an OpenAI-compatible model to summarize individual emails and draft replies.

## Start

Run this command from the repository directory.

```sh
docker compose up
```

When the images finish building, open [Layzure on this computer](http://localhost:1780).

Have your domain's DNS dashboard and your router or server firewall settings handy. For direct inbound mail, your computer needs a stable public IPv4 address or a router that can forward public TCP ports 25 and 80 to it. If your provider uses CGNAT or blocks incoming SMTP, ask for a public IPv4 address with port 25 available. A public server can also run Layzure.

## What setup verifies

1. **Your mailbox.** Choose your email address and save your password in a password manager.
2. **Home connection.** Point the chosen mail hostname to your public IPv4 address with an A record. Set a single MX record pointing to that hostname. If the domain already receives email, use a separate mail domain or subdomain for setup. Forward TCP 25 for mail and TCP 80 for the certificate challenge. Layzure checks the published address and MX through public DNS.
3. **Sending mail.** To send directly, allow outbound TCP 25 and set reverse DNS (PTR) for your public IP to the mail hostname in your hosting provider’s control panel. Publish the SPF, DKIM, and DMARC records shown in the wizard. Layzure creates and keeps its own DKIM private key. If your connection cannot send directly, choose a relay that permits personal correspondence and supports authentication over port 587 with STARTTLS. Publish the relay's SPF and DKIM records and your domain's DMARC record.
4. **Go live.** Layzure obtains a Let's Encrypt certificate, then shows a temporary address for a test email from an external mailbox. In relay mode, Layzure sends the test through your relay automatically. The setup listener accepts only the test recipient and discards its body. After the message arrives, **Start mail server** enables Postfix and Dovecot.

The built-in inbox can open recent messages and queue plain-text email. Your phone or desktop email client can also use IMAP on TCP 993 with SSL/TLS and authenticated SMTP on TCP 587 with STARTTLS. Use the full email address as the username and the certified mail hostname as the server name. The browser saves a copy of newly queued mail in the IMAP Sent folder. Use Inbox or Sent to search subject, sender, and recipient across the folder. Open Settings for the email app connection details.

## Network and recovery

- The browser dashboard is available only over the host's loopback interface. For a server reached over SSH, forward a local port with `ssh -N -L 1780:127.0.0.1:1780 user@server`, then open [the local dashboard](http://localhost:1780).
- If port 80 is already used by a web server, set `LAYZURE_HTTP_BIND=127.0.0.1` and `LAYZURE_HTTP_PORT=1781` in `.env`. Proxy only `/.well-known/acme-challenge/` on the public mail hostname to `http://127.0.0.1:1781`, preserving the Host header and request path. Leave this route in place for automatic renewal.
- Client ports 587 and 993 also default to loopback. To use a phone or desktop on a trusted LAN or VPN, set `LAYZURE_CLIENT_BIND` to the host address on that network and resolve the certified mail hostname to it for those clients.
- If your public IP changes, update the mail hostname's A record. Plan for domain and relay account renewals. Use a separate contact address for provider alerts and account recovery.
- For a consistent backup, stop the stack and take an encrypted copy of the `settings`, `runtime`, `mail-config`, `messages`, and `mail-state` Compose volumes, plus local deployment settings and integration files. They contain private mail and credentials. Test restoring them to a separate project before relying on the backup. `docker compose down` keeps these volumes. `docker compose down --volumes` deletes them.

## Agent

Open Agent and enter the model server's base URL, model ID, and API key if required. Layzure uses the OpenAI Go library and the Chat Completions endpoint. For a model server on the Docker host, use a URL like `http://host.docker.internal:11434/v1` and make sure it listens on an interface reachable from Docker.

Choose an email in Agent or click **Open in Agent** in the mail reader. A summary or draft sends the chosen message’s headers and text preview to the configured endpoint. Layzure keeps model settings in the current browser page. Use **Use draft in compose** to review and edit a generated reply before sending.

## Appearance themes

Open **Appearance** to choose light, dark, or system mode. In Plugins or Appearance, use **Import theme** to install a community appearance plugin from a JSON file. Layzure applies the plugin’s light or dark palette according to the active mode. The selection and imported themes are saved in that browser.

Developers can distribute a [version 1 theme manifest](frontend/public/themes/moss.json). Provide a lowercase `id` made of letters, digits, and hyphens, a display `name`, and `light` and `dark` palettes. Importing a manifest with an installed ID updates that theme. Each palette may override the supported shadcn colors listed below. Omitted colors inherit the default value for the active mode. Color values accept three- or six-digit hex. An optional integer `radius` from 0 to 24 sets the base corner radius in pixels.

```text
background, foreground, card, card-foreground, popover, popover-foreground,
primary, primary-foreground, secondary, secondary-foreground, muted,
muted-foreground, accent, accent-foreground, destructive, border, input, ring
```

Theme manifests are declarative. Layzure reads the supported values and applies them to local CSS variables. Test focus states, input borders, and text contrast in both modes before distributing a theme.

## Integrations

An integration is a versioned manifest backed by a webhook. Developers can distribute the manifest alongside their implementation. Open Plugins and use **Import integration** to install a manifest, or place one in `integrations/<id>.json` on the server. Plugins lists both sources. Remove dashboard imports in Plugins and manage server files in the integrations directory. For example, save this as `integrations/personal-notes.json`.

```json
{
  "version": 1,
  "id": "personal-notes",
  "name": "Personal notes",
  "description": "Save the selected email to your notes service.",
  "endpoint": "https://notes.example.com/incoming-mail",
  "tokenEnv": "LAYZURE_INTEGRATION_NOTES_TOKEN"
}
```

The filename must match the ID. IDs use lowercase letters, digits, and hyphens. To require a bearer token, use a variable starting with `LAYZURE_INTEGRATION_`, add it to the local `.env.integrations` file, and run `docker compose up -d` to apply it. If the receiver needs no token, omit `tokenEnv`. Use HTTPS for a receiver outside a trusted network.

When a person selects an email and clicks **Send to integration**, Layzure POSTs this shape to the displayed endpoint. The receiver should return a 2xx response after accepting the event. A user can invoke an integration more than once for the same email.

```json
{
  "version": 1,
  "event": "message.exported",
  "message": {
    "uid": 42,
    "subject": "Saturday plans",
    "from": "Taylor <taylor@example.com>",
    "date": "2026-12-15T08:00:00Z",
    "unread": false,
    "text": "See you Saturday.",
    "truncated": false
  }
}
```

The payload excludes attachments and mailbox credentials. Treat its message content as untrusted text.

## Development

Use Go 1.25 or newer and Node 24. Run checks with `go test ./...`, `go vet ./...`, and `npm --prefix frontend ci && npm --prefix frontend run build`. With Compose running, `npm --prefix frontend run dev` starts Vite and proxies API calls to the local dashboard.

The application image ships the built frontend with the Go API. The mail service currently runs in a separate Docker Mailserver container.
