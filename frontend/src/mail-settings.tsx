import { useState, type ReactNode } from 'react'
import { CheckIcon, CopyIcon, GearSixIcon, PaperPlaneTiltIcon } from '@phosphor-icons/react'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import type { SetupState } from './api'

function Snippet({ label, code }: { label: string, code: string }) {
  const [copied, setCopied] = useState(false)
  const [failed, setFailed] = useState(false)
  return (
    <div className="smtp-snippet">
      <div className="smtp-snippet-head">
        <span>{label}</span>
        <Button type="button" size="icon-xs" variant="ghost" aria-label={copied ? 'Copied' : 'Copy ' + label} onClick={async () => {
          try {
            await navigator.clipboard.writeText(code)
            setCopied(true)
            setFailed(false)
            window.setTimeout(() => setCopied(false), 1500)
          } catch {
            setFailed(true)
          }
        }}>{copied ? <CheckIcon /> : <CopyIcon />}</Button>
      </div>
      <pre><code>{code}</code></pre>
      {failed && <small role="status">Select and copy the text.</small>}
    </div>
  )
}

export function MailSettings({ state, children }: { state: SetupState, children?: ReactNode }) {
  const host = state.host ?? 'mail.example.com'
  const address = state.address ?? 'you@example.com'
  const python = [
    'import smtplib',
    'from email.message import EmailMessage',
    '',
    'message = EmailMessage()',
    `message["From"] = "${address}"`,
    'message["To"] = "someone@example.net"',
    'message["Subject"] = "Hello from Layzure"',
    'message.set_content("Sent through the Layzure SMTP server.")',
    '',
    `with smtplib.SMTP("${host}", 587) as server:`,
    '    server.starttls()',
    `    server.login("${address}", "your-mailbox-password")`,
    '    server.send_message(message)',
    '',
  ].join('\n')
  const node = [
    'import nodemailer from "nodemailer"',
    '',
    'const transport = nodemailer.createTransport({',
    `  host: "${host}",`,
    '  port: 587,',
    '  secure: false,',
    `  auth: { user: "${address}", pass: "your-mailbox-password" },`,
    '})',
    '',
    'await transport.sendMail({',
    `  from: "${address}",`,
    '  to: "someone@example.net",',
    '  subject: "Hello from Layzure",',
    '  text: "Sent through the Layzure SMTP server.",',
    '})',
    '',
  ].join('\n')
  const curl = [
    'curl --ssl-reqd \\',
    `  --url smtp://${host}:587 \\`,
    `  --user '${address}:your-mailbox-password' \\`,
    `  --mail-from ${address} \\`,
    '  --mail-rcpt someone@example.net \\',
    '  --upload-file message.eml',
    '',
  ].join('\n')
  return (
    <div className="mail-settings-grid">
      <Card className="mail-settings-card">
        <CardHeader>
          <h2><GearSixIcon aria-hidden /> Email app settings</h2>
          <CardDescription>Use these details to connect another email app.</CardDescription>
        </CardHeader>
        <CardContent className="client-settings">
          <dl>
            <dt>Username</dt><dd>{state.address}</dd>
            <dt>Mail hostname</dt><dd>{state.host}</dd>
            <dt>Incoming</dt><dd>IMAP over SSL/TLS on TCP port 993</dd>
            <dt>Outgoing</dt><dd>SMTP with STARTTLS on TCP port 587</dd>
            <dt>Certificate expires</dt><dd>{state.certExpiry ? new Date(state.certExpiry).toLocaleDateString() : 'Certificate missing or expired'}</dd>
          </dl>
          {state.webmailURL && <p><a className="theme-example" href={state.webmailURL}>Open webmail on this or another device</a></p>}
          <p className="muted">Use your mailbox password. Client ports are local by default. Your email app must resolve the mail hostname to this machine.</p>
        </CardContent>
      </Card>
      <Card className="mail-settings-card">
        <CardHeader>
          <h2><PaperPlaneTiltIcon aria-hidden /> Send email from your code</h2>
          <CardDescription>Use the Layzure SMTP server to send messages from a script or application.</CardDescription>
        </CardHeader>
        <CardContent className="smtp-settings">
          <dl className="client-settings">
            <dt>SMTP host</dt><dd>{host}</dd>
            <dt>Port</dt><dd>587 with STARTTLS</dd>
            <dt>Username</dt><dd>{address}</dd>
            <dt>Password</dt><dd>Your mailbox password</dd>
          </dl>
          <p className="muted">Sign in with the full address and its mailbox password. Layzure only accepts the password after the connection is upgraded to TLS.</p>
          <Snippet label="Python" code={python} />
          <Snippet label="Node.js" code={node} />
          <Snippet label="curl" code={curl} />
          <p className="muted">Port 587 stays on localhost by default. To send from another machine, allow the port through your firewall and set <code>LAYZURE_CLIENT_BIND</code> in your environment before you restart the mail container. Anyone who can reach the port may try to sign in, so keep it behind a firewall and use long mailbox passwords.</p>
        </CardContent>
      </Card>
      {children}
    </div>
  )
}
