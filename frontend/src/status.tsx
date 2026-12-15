import type { SetupState } from './api'
import { Mailbox } from "./mailbox"

export function MailStatus({ state }: { state: SetupState }) {
  return <>
    <div className="intro">
      <p className="caption" role="status">{state.mailOnline ? 'Mail is online' : 'Starting mail services'}</p>
      <h1>Your mailbox</h1>
      <p>{state.address}</p>
    </div>
    <Mailbox state={state} />
    <section className="card instruction status">
      <h2>Connect an email app</h2>
      <dl>
        <dt>Username</dt><dd>{state.address}</dd>
        <dt>Mail hostname</dt><dd>{state.host}</dd>
        <dt>Incoming</dt><dd>IMAP · TCP 993 · SSL/TLS</dd>
        <dt>Outgoing</dt><dd>SMTP · TCP 587 · STARTTLS</dd>
        <dt>Certificate expires</dt><dd>{state.certExpiry ? new Date(state.certExpiry).toLocaleDateString() : 'Certificate missing or expired'}</dd>
      </dl>
      <p>Use the mailbox password you created in setup. By default, the mail client ports are available on this computer only. Your email app must resolve the mail hostname to this computer.</p>
    </section>
  </>
}
