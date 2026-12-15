import { CaretDownIcon, GearSixIcon } from '@phosphor-icons/react'
import { Badge } from '@/components/ui/badge'
import { Card, CardContent } from '@/components/ui/card'
import type { SetupState } from './api'
import { Mailbox } from './mailbox'

export function MailStatus({ state }: { state: SetupState }) {
  return <>
    <div className="intro mailbox-intro">
      <div>
        <h1>Inbox</h1>
        <p>{state.address}</p>
      </div>
      <Badge variant="outline" className="mail-badge" role="status">
        {state.mailOnline ? 'Mail online' : 'Starting mail services'}
      </Badge>
    </div>
    <Mailbox state={state} />
    <Card className="client-card">
      <CardContent>
        <details className="client-settings">
          <summary><GearSixIcon size={18} aria-hidden /> Email app settings <CaretDownIcon size={15} aria-hidden /></summary>
          <dl>
            <dt>Username</dt><dd>{state.address}</dd>
            <dt>Mail hostname</dt><dd>{state.host}</dd>
            <dt>Incoming</dt><dd>IMAP over SSL/TLS on TCP port 993</dd>
            <dt>Outgoing</dt><dd>SMTP with STARTTLS on TCP port 587</dd>
            <dt>Certificate expires</dt><dd>{state.certExpiry ? new Date(state.certExpiry).toLocaleDateString() : 'Certificate missing or expired'}</dd>
          </dl>
          <p className="muted">Use the mailbox password you created in setup. Client ports are local by default. Your email app must resolve the mail hostname to this machine.</p>
        </details>
      </CardContent>
    </Card>
  </>
}
