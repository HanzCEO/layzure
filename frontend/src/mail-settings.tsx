import type { ReactNode } from 'react'
import { GearSixIcon } from '@phosphor-icons/react'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import type { SetupState } from './api'

export function MailSettings({ state, children }: { state: SetupState, children?: ReactNode }) {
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
      {children}
    </div>
  )
}
