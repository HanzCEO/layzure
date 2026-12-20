import { useEffect, useRef, useState, type FormEvent } from 'react'
import {
  ArrowLeftIcon, ArrowRightIcon, CheckIcon, CircleNotchIcon, EnvelopeSimpleIcon,
  GlobeHemisphereWestIcon, LockSimpleIcon, PlusIcon, ShieldCheckIcon,
} from '@phosphor-icons/react'
import { api, type DomainDraft, type Domains, type HostedDomain, type SetupState } from './api'
import { AddressFields, Copy, DirectDNS, Field, MailboxPassword, Note, Sidebar } from './setup-ui'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader } from '@/components/ui/card'

const steps = [
  { name: 'Your new mailbox', subtitle: 'Domain and address', icon: EnvelopeSimpleIcon },
  { name: 'Connect your domain', subtitle: 'DNS and sending', icon: GlobeHemisphereWestIcon },
  { name: 'Set your password', subtitle: 'Mailbox access', icon: LockSimpleIcon },
  { name: 'Verify delivery', subtitle: 'Connection test', icon: ShieldCheckIcon },
]
const introductions = [
  'Choose the address you want to host on this server.',
  'Point your new domain to this server and authorize it to send mail.',
  'Choose the password you’ll use to sign in to this mailbox.',
  'Send a message from another mail service to check that your new address can receive email.',
]

export function DomainSettings({ domains, error, access, onRetry, onSetup, onSignIn, onSelectMailbox }: {
  domains?: Domains
  error: string
  access: 'manage' | 'sign-in' | 'owner-required'
  onRetry: () => void
  onSetup: () => void
  onSignIn: () => void
  onSelectMailbox?: (address: string) => void
}) {
  return (
    <Card className="mail-settings-card">
      <CardHeader>
        <h2><GlobeHemisphereWestIcon aria-hidden /> Domains</h2>
        <CardDescription>Manage the email domains hosted on this server.</CardDescription>
      </CardHeader>
      <CardContent className="domain-settings">
        {access !== 'manage' ? <>
          <p className="muted">Sign in with the original mailbox to add or manage domains.</p>
          {access === 'sign-in' && <Button variant="outline" onClick={onSignIn}>Sign in</Button>}
        </> : <>
          {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
          {!domains ? error ? <Button variant="outline" onClick={onRetry}>Retry</Button> :
            <p role="status" className="muted">Loading domains…</p> : <>
            <ul className="hosted-domains">
              {domains.hosted.map(domain => <li key={domain.domain}>
                <div><strong>{domain.domain}</strong><small>{domain.address}</small></div>
                {onSelectMailbox && <Button variant="outline" size="sm" aria-label={`Open ${domain.address}`} onClick={() => onSelectMailbox(domain.address)}>Open mailbox</Button>}
              </li>)}
            </ul>
            <Button variant="outline" onClick={onSetup}>
              {domains.draft ? <ArrowRightIcon /> : <PlusIcon />}
              {domains.draft ? `Resume ${domains.draft.domain}` : 'Add domain'}
            </Button>
          </>}
        </>}
      </CardContent>
    </Card>
  )
}

function DomainDNS({ state, draft }: { state: SetupState, draft: DomainDraft }) {
  return <>
    <section className="instruction">
      <h2>Route incoming mail to {state.host}</h2>
      <div className="table-scroll"><table>
        <thead><tr><th>Type</th><th>Name</th><th>Value</th></tr></thead>
        <tbody><tr><td>MX</td><td><Copy value={draft.domain} /></td><td><Copy value={state.host!} /><small>Priority 10</small></td></tr></tbody>
      </table></div>
      <p>In some DNS dashboards, enter <code>@</code> for the name. This domain uses the same mail hostname and certificate as your first mailbox.</p>
    </section>
    {state.mode === 'direct' ? <DirectDNS state={{ ...state, dkimRecord: draft.dkimRecord }} sharedHost /> : <>
      <section className="instruction">
        <h2>Authorize the domain with your relay</h2>
        <p>Add <strong>{draft.domain}</strong> to your provider, publish its SPF and DKIM records, and allow your existing SMTP credentials to send from {draft.address}.</p>
        <p>For a new domain, add this DMARC TXT record at <Copy value={`_dmarc.${draft.domain}`} />.</p>
        <Copy value="v=DMARC1; p=none" />
      </section>
      <Field label="DKIM selector" name="selector" defaultValue={draft.selector} placeholder="For example, s1" hint="The part before ._domainkey in your relay’s DKIM record." />
    </>}
    <Note>If this domain already receives mail, use a new domain or subdomain. Changing its MX record redirects delivery.</Note>
  </>
}

export function DomainWizard({ state, draft, refresh, onClose, onOpenMailbox }: {
  state: SetupState
  draft?: DomainDraft
  refresh: () => Promise<Domains>
  onClose: () => void
  onOpenMailbox: (address: string) => void
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [completed, setCompleted] = useState<HostedDomain>()
  const [editDNS, setEditDNS] = useState(false)
  const rememberedPassword = useRef('')
  const heading = useRef<HTMLHeadingElement>(null)
  const step = !draft ? 0 : draft.phase === 'dns' || editDNS ? 1 : draft.phase === 'password' ? 2 : 3
  useEffect(() => { heading.current?.focus() }, [step, completed])

  async function run(path: string, data: object = {}) {
    if (busy) return
    setError('')
    setBusy(true)
    try {
      await api('domains/' + path, data)
      if (path === 'provision' && 'password' in data) rememberedPassword.current = String(data.password)
      if (path === 'verify' && draft) {
        rememberedPassword.current = ''
        setCompleted(draft)
      }
      await refresh()
      setEditDNS(false)
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setBusy(false)
    }
  }

  function next(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const data = Object.fromEntries(new FormData(event.currentTarget))
    if (step === 3 && rememberedPassword.current) data.password = rememberedPassword.current
    void run(['start', 'dns', 'provision', 'verify'][step], data)
  }

  return (
    <div className="workspace setup-workspace">
      <Sidebar steps={steps} step={completed ? steps.length : step} label="Add domain" />
      <main className="setup-main">
        <div className="intro">
          {!completed && <p className="step-count">Step {step + 1} of {steps.length}</p>}
          <h1 ref={heading} tabIndex={-1}>{completed ? 'Your domain is live' : steps[step].name}</h1>
          <p>{completed ? `${completed.address} is ready to use.` : introductions[step]}</p>
        </div>
        {completed ? (
          <Card className="setup-card">
            <CardContent className="setup-fields">
              <div className="connection-state verified" role="status"><CheckIcon size={23} weight="bold" />
                <div><strong>Test message received</strong><p>{state.webmail ? 'Sign out and sign back in with your new address and password to open its inbox.' : 'Open the inbox to see your test email and send your first message.'}</p></div>
              </div>
              {state.webmailURL && <p>Use <a className="theme-example" href={state.webmailURL}>your existing webmail</a> to sign in with <strong>{completed.address}</strong>.</p>}
              {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
            </CardContent>
            <CardFooter className="actions">
              {state.webmail ? <Button className="continue-button" disabled={busy} onClick={onClose}>Done</Button> : <>
                <Button variant="ghost" disabled={busy} onClick={onClose}>Back to mail</Button>
                <Button className="continue-button" disabled={busy} onClick={() => onOpenMailbox(completed.address)}>Open mailbox <ArrowRightIcon /></Button>
              </>}
            </CardFooter>
          </Card>
        ) : <form onSubmit={next}>
          <Card className="setup-card">
            <CardContent>
              <fieldset className="setup-fields" key={step} disabled={busy}>
                {step === 0 && <AddressFields />}
                {step === 1 && draft && <DomainDNS state={state} draft={draft} />}
                {step === 2 && <><Note>You're creating <strong>{draft?.address}</strong>.</Note><MailboxPassword /></>}
                {step === 3 && draft && <>
                  <section className="instruction">
                    <h2>Send this test from another provider</h2>
                    <dl className="test-message">
                      <dt>To</dt><dd><Copy value={draft.address} /></dd>
                      <dt>Subject</dt><dd><Copy value={draft.testSubject!} /></dd>
                    </dl>
                    <p>Use any message body. If the sender reports that the address doesn’t exist, give the mail server a moment to load the mailbox and try sending again.</p>
                  </section>
                  {!rememberedPassword.current && <MailboxPassword existing />}
                </>}
              </fieldset>
              {error && <Alert className="form-error" variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
            </CardContent>
            <CardFooter className="actions domain-wizard-actions">
              <Button variant="ghost" type="button" disabled={busy} onClick={onClose}><ArrowLeftIcon />{draft ? 'Finish later' : 'Back to mail'}</Button>
              {step === 1 && draft && (draft.phase === 'dns' || editDNS) && <Button variant="ghost" type="button" disabled={busy} onClick={() => void run('discard')}>Start over</Button>}
              {step === 2 && <Button variant="ghost" type="button" disabled={busy} onClick={() => { setError(''); setEditDNS(true) }}>Review DNS</Button>}
              <Button className="continue-button" type="submit" disabled={busy}>
                {busy ? ['Saving…', 'Checking DNS…', 'Preparing…', 'Checking delivery…'][step] : ['Continue', 'Check DNS', 'Prepare mailbox', 'Find test message'][step]}
                {busy ? <CircleNotchIcon className="spinner" /> : <ArrowRightIcon />}
              </Button>
            </CardFooter>
          </Card>
        </form>}
      </main>
    </div>
  )
}
