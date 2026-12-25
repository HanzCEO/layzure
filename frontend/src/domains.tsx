import { useEffect, useRef, useState, type FormEvent } from 'react'
import {
  ArrowLeftIcon, ArrowRightIcon, CheckCircleIcon, CheckIcon, CircleNotchIcon, ClockIcon, EnvelopeSimpleIcon,
  GlobeHemisphereWestIcon, LockSimpleIcon, MinusCircleIcon, PlusIcon, ShieldCheckIcon, WarningCircleIcon,
} from '@phosphor-icons/react'
import { api, type DNSRecordStatus, type DomainDraft, type Domains, type HostedDomain, type SetupState } from './api'
import { AddressFields, Copy, Field, MailboxPassword, Note, Sidebar } from './setup-ui'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardFooter, CardHeader } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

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

export function DomainSettings({ domains, error, canManageDomains, adminDomains, onRetry, onSetup, onSelectMailbox }: {
  domains?: Domains
  error: string
  canManageDomains: boolean
  adminDomains?: string[]
  onRetry: () => void
  onSetup: () => void
  onSelectMailbox?: (address: string) => void
}) {
  const [target, setTarget] = useState<string>()
  const canAddMailbox = (domain: string) => canManageDomains || (adminDomains ?? []).includes(domain)
  return (
    <Card className="mail-settings-card">
      <CardHeader>
        <h2><GlobeHemisphereWestIcon aria-hidden /> Domains</h2>
        <CardDescription>Manage the email domains and mailboxes hosted on this server.</CardDescription>
      </CardHeader>
      <CardContent className="domain-settings">
        {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
        {!domains ? (error ? <Button variant="outline" onClick={onRetry}>Retry</Button> :
          <p role="status" className="muted">Loading domains…</p>) : <>
          {domains.hosted.length === 0 && <p className="muted">No domain is available for this mailbox to manage.</p>}
          <ul className="hosted-domains">
            {domains.hosted.map(domain => <li key={domain.domain}>
              <div>
                <strong>{domain.domain}</strong>
                <small>{domain.address}</small>
                <ul className="domain-mailboxes">
                  {(domains.mailboxes ?? []).filter(box => box.domain === domain.domain).map(box =>
                    <li key={box.address}><small>{box.address}</small></li>)}
                </ul>
              </div>
              <div className="domain-actions">
                {canAddMailbox(domain.domain) && <Button variant="outline" size="sm" onClick={() => setTarget(domain.domain)}><PlusIcon /> Add mailbox</Button>}
                {onSelectMailbox && <Button variant="outline" size="sm" aria-label={`Open ${domain.address}`} onClick={() => onSelectMailbox(domain.address)}>Open mailbox</Button>}
              </div>
            </li>)}
          </ul>
          {canManageDomains && <Button variant="outline" onClick={onSetup}>
            {domains.draft ? <ArrowRightIcon /> : <PlusIcon />}
            {domains.draft ? `Resume ${domains.draft.domain}` : 'Add domain'}
          </Button>}
        </>}
      </CardContent>
      <MailboxDialog domain={target} onClose={() => setTarget(undefined)} onCreated={() => { setTarget(undefined); onRetry() }} />
    </Card>
  )
}

function MailboxDialog({ domain, onClose, onCreated }: { domain?: string, onClose: () => void, onCreated: () => void }) {
  const [pending, setPending] = useState(false)
  const [error, setError] = useState('')

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!domain || pending) return
    const data = Object.fromEntries(new FormData(event.currentTarget))
    setError('')
    setPending(true)
    try {
      await api('mailboxes', { domain, mailbox: data.mailbox, password: data.password })
      onCreated()
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setPending(false)
    }
  }

  return (
    <Dialog open={!!domain} onOpenChange={open => { if (!open && !pending) { onClose(); setError('') } }}>
      <DialogContent className="compose-dialog" showCloseButton={!pending}>
        <DialogHeader>
          <DialogTitle>Add a mailbox</DialogTitle>
          <DialogDescription>Create another address under {domain}.</DialogDescription>
        </DialogHeader>
        <form className="compose-message" onSubmit={submit}>
          <fieldset disabled={pending} className="setup-fields">
            <Label className="field">
              <span>Mailbox name</span>
              <Input name="mailbox" placeholder="support" autoCapitalize="none" spellCheck={false} autoComplete="off" required />
              <small>This becomes the part before @{domain}.</small>
            </Label>
            <Field label="Mailbox password" name="password" type="password" autoComplete="new-password" minLength={12} maxLength={72}
              hint="Use at least 12 characters. Save it in your password manager so you can connect email apps." />
          </fieldset>
          {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
          <DialogFooter>
            <Button variant="ghost" type="button" disabled={pending} onClick={onClose}>Close</Button>
            <Button type="submit" disabled={pending}>{pending ? 'Creating…' : 'Create mailbox'}</Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}

const dnsStatuses = {
  verified: { label: 'Verified', icon: CheckCircleIcon },
  missing: { label: 'Not visible yet', icon: ClockIcon },
  mismatch: { label: 'Check value', icon: WarningCircleIcon },
  duplicate: { label: 'Multiple records', icon: WarningCircleIcon },
  unavailable: { label: 'Lookup failed', icon: WarningCircleIcon },
  'selector-required': { label: 'Check selector', icon: WarningCircleIcon },
  checking: { label: 'Checking', icon: CircleNotchIcon },
  unchecked: { label: 'Not checked', icon: MinusCircleIcon },
}

function DNSStatus({ record, status }: { record: string, status: DNSRecordStatus | 'checking' | 'unchecked' }) {
  const { label, icon: Icon } = dnsStatuses[status]
  return <span className="dns-status" data-status={status} aria-label={`${record}: ${label}`} role="img">
    <Icon size={15} aria-hidden className={status === 'checking' ? 'spinner' : undefined} />
    <span>{label}</span>
  </span>
}

function DomainDNS({ state, draft, checking }: { state: SetupState, draft: DomainDraft, checking: boolean }) {
  const [selector, setSelector] = useState(draft.selector ?? '')
  const normalizedSelector = selector.trim().toLowerCase().replace(/\.$/, '')
  const direct = state.mode === 'direct'
  const duplicateSPF = draft.dns?.spf === 'duplicate'
  const spfValue = duplicateSPF ? (
    direct ? <>Merge the SPF records into one TXT record. Keep your existing senders and put <code>ip4:{state.ip}</code> before the final <code>all</code> mechanism.</> :
      'Merge your existing and relay SPF settings into one TXT record.'
  ) : direct ? <Copy value={`v=spf1 ip4:${state.ip} -all`} /> : 'Use your relay’s SPF record'
  const records = [
    { key: 'mx', label: 'MX', name: draft.domain, value: <><Copy value={state.host!} /><small>Priority 10</small></> },
    { key: 'spf', label: 'SPF · TXT', name: draft.domain, value: spfValue },
    {
      key: 'dkim', label: direct ? 'DKIM · TXT' : 'DKIM · TXT or CNAME',
      name: direct ? `layzure._domainkey.${draft.domain}` : normalizedSelector ? `${normalizedSelector}._domainkey.${draft.domain}` : undefined,
      value: direct && draft.dkimRecord ? <Copy value={draft.dkimRecord} name="DKIM TXT value" compact /> : 'Use your relay’s DKIM record',
    },
    { key: 'dmarc', label: 'DMARC · TXT', name: `_dmarc.${draft.domain}`, value: <Copy value="v=DMARC1; p=none" /> },
  ] as const
  return <>
    {!direct && <Field label="DKIM selector" name="selector" defaultValue={draft.selector} placeholder="For example, s1"
      hint="The part before ._domainkey in your relay’s DKIM record." onChange={event => setSelector(event.target.value)} />}
    <section className="instruction">
      <h2>DNS records for {draft.domain}</h2>
      <div className="table-scroll" aria-live="polite"><table className="domain-dns-table">
        <thead><tr><th scope="col">Record</th><th scope="col">Name</th><th scope="col">Value</th></tr></thead>
        <tbody>{records.map(({ key, label, name, value }) => {
          const checked = key !== 'dkim' || direct || normalizedSelector === draft.selector
          const status = checking ? 'checking' : (checked && draft.dns?.[key]) || 'unchecked'
          return <tr key={key}>
            <td><strong>{label}</strong><DNSStatus record={key.toUpperCase()} status={status} /></td>
            <td>{name ? <Copy value={name} /> : 'Enter selector above'}</td>
            <td>{value}</td>
          </tr>
        })}</tbody>
      </table></div>
      <p>Some DNS dashboards use <code>@</code> for {draft.domain}. DNS changes can take time to appear.</p>
      {direct && !duplicateSPF && <p>If you already have an SPF record, add <code>ip4:{state.ip}</code> to it and keep a single SPF record.</p>}
      {!direct && <p>Authorize {draft.address} with your relay provider using your existing SMTP credentials.</p>}
    </section>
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
  const [pending, setPending] = useState('')
  const busy = pending !== ''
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
    setPending(path)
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
      setPending('')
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
                {step === 1 && draft && <DomainDNS state={state} draft={draft} checking={pending === 'dns'} />}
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
                {busy ? ['Saving…', 'Checking DNS…', 'Preparing…', 'Checking delivery…'][step] : ['Continue', draft?.dns ? 'Recheck DNS' : 'Check DNS', 'Prepare mailbox', 'Find test message'][step]}
                {busy ? <CircleNotchIcon className="spinner" /> : <ArrowRightIcon />}
              </Button>
            </CardFooter>
          </Card>
        </form>}
      </main>
    </div>
  )
}
