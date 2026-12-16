import { useEffect, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import {
  ArrowLeftIcon, ArrowRightIcon, CheckIcon, CircleNotchIcon, CopyIcon, EnvelopeSimpleIcon,
  GlobeHemisphereWestIcon, InfoIcon, PaperPlaneTiltIcon, ShieldCheckIcon,
} from '@phosphor-icons/react'
import { createRoot } from 'react-dom/client'
import { api, type SetupState } from './api'
import { Mailbox } from './mailbox'
import { Appearance, AppearanceProvider } from './appearance'
import { applyAppearance, loadAppearance } from '@/lib/appearance'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardFooter } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import '@fontsource/questrial/400.css'
import './theme.css'
import './styles.scss'

const steps = [
  { name: 'Your mailbox', subtitle: 'Domain and address', icon: EnvelopeSimpleIcon },
  { name: 'Mail connection', subtitle: 'DNS and network', icon: GlobeHemisphereWestIcon },
  { name: 'Sending mail', subtitle: 'Delivery and signing', icon: PaperPlaneTiltIcon },
  { name: 'Go live', subtitle: 'Connection test', icon: ShieldCheckIcon },
]

const introductions = [
  'Choose the domain and address you’ll use for your personal email.',
  'Point your domain at the machine running Layzure so other mail servers can find it.',
  'Choose how Layzure delivers outgoing messages and set up domain authentication.',
  'Layzure will get a security certificate and verify that a real email can reach your server.',
]

function Sidebar({ step }: { step?: number }) {
  return (
    <aside className="sidebar">
      <nav aria-label="Setup progress">
        <p className="sidebar-label">Setup</p>
        <ol className="steps">
          {steps.map(({ name, subtitle, icon: Icon }, index) => (
            <li key={name} className={index === step ? 'current' : step !== undefined && index < step ? 'complete' : ''} aria-current={index === step ? 'step' : undefined}>
              <span className="step-icon">{step !== undefined && index < step ? <CheckIcon weight="bold" /> : <Icon />}</span>
              <span className="step-text"><strong>{name}</strong><small>{subtitle}</small></span>
            </li>
          ))}
        </ol>
      </nav>
    </aside>
  )
}

function Copy({ value, name = value, compact = false }: { value: string, name?: string, compact?: boolean }) {
  const [copied, setCopied] = useState(false)
  const [failed, setFailed] = useState(false)
  const [expanded, setExpanded] = useState(false)
  return (
    <span className={cn('copy', compact && 'copy-compact')}>
      <span className="copy-text">
        <code>{compact && !expanded ? value.slice(0, 42) + '…' : value}</code>
        <Button type="button" size="icon-xs" variant="ghost" aria-label={copied ? 'Copied' : 'Copy ' + name} onClick={async () => {
          try {
            await navigator.clipboard.writeText(value)
            setCopied(true)
            setFailed(false)
            window.setTimeout(() => setCopied(false), 1500)
          } catch {
            setFailed(true)
            setExpanded(true)
          }
        }}>{copied ? <CheckIcon /> : <CopyIcon />}</Button>
      </span>
      {compact && <button type="button" className="copy-disclosure" aria-expanded={expanded} onClick={() => setExpanded(!expanded)}>
        {expanded ? 'Show less' : 'Show full value'}
      </button>}
      {failed && <small role="status">Select and copy the text.</small>}
    </span>
  )
}

function Note({ children }: { children: ReactNode }) {
  return <Alert className="note" role="note"><InfoIcon aria-hidden /><AlertDescription>{children}</AlertDescription></Alert>
}

function Field({ label, name, hint, type = 'text', placeholder, defaultValue, autoComplete, maxLength, minLength }: {
  label: string
  name: string
  hint?: string
  type?: string
  placeholder?: string
  defaultValue?: string
  autoComplete?: string
  maxLength?: number
  minLength?: number
}) {
  return (
    <Label className="field">
      <span>{label}</span>
      <Input name={name} type={type} placeholder={placeholder} defaultValue={defaultValue} autoComplete={autoComplete} maxLength={maxLength} minLength={minLength} aria-describedby={hint ? name + '-hint' : undefined} required />
      {hint && <small id={name + '-hint'}>{hint}</small>}
    </Label>
  )
}

function Identity({ state }: { state: SetupState }) {
  return <>
    <div className="address-fields" role="group" aria-label="Email address" aria-describedby="address-hint">
      <Label htmlFor="mailbox" className="mailbox-name-label">Mailbox name</Label>
      <Input id="mailbox" name="mailbox" className="mailbox-name-input" placeholder="hello" defaultValue={state.mailbox} autoComplete="username" autoCapitalize="none" spellCheck={false} required />
      <span className="address-separator" aria-hidden="true">@</span>
      <Label htmlFor="domain" className="mailbox-domain-label">Your domain</Label>
      <Input id="domain" name="domain" className="mailbox-domain-input" placeholder="example.com" defaultValue={state.domain} autoCapitalize="none" spellCheck={false} required />
      <small id="address-hint">Use a domain or subdomain you can manage in your DNS dashboard.</small>
    </div>
    <Field label="Mailbox password" name="password" type="password" autoComplete="new-password" minLength={12} maxLength={72} hint="Use at least 12 characters. Save it in your password manager so you can connect your email apps." />
  </>
}

function Network({ state }: { state: SetupState }) {
  const [ip, setIP] = useState(state.ip ?? '')
  return <>
    <Label className="field">
      <span>Your server’s public IPv4 address</span>
      <Input name="ip" value={ip} onChange={event => setIP(event.target.value)} placeholder="Enter your server’s public IP" aria-describedby="ip-hint" required />
      <small id="ip-hint">On a VPS, use the address shown in your hosting dashboard. At home, look for “WAN IPv4” in your router.</small>
    </Label>
    <section className="instruction">
      <h2>Add two records in your DNS dashboard</h2>
      <div className="table-scroll"><table>
        <thead><tr><th>Type</th><th>Name</th><th>Value</th></tr></thead>
        <tbody>
          <tr><td>A</td><td><Copy value={state.host!} /></td><td>{ip ? <Copy value={ip} /> : 'Your public IPv4'}</td></tr>
          <tr><td>MX</td><td><Copy value={state.domain!} /></td><td><Copy value={state.host!} /><small>Priority 10</small></td></tr>
        </tbody>
      </table></div>
      <p>Some DNS dashboards ask for <code>mail</code> and <code>@</code> when editing this domain. Use DNS-only mode for the A record. If this domain already receives mail, go back and choose a separate domain or subdomain.</p>
    </section>
    <section className="instruction">
      <h2>Allow incoming TCP ports 25 and 80</h2>
      <p>On a VPS, allow TCP <strong>25</strong> for incoming mail and route TCP <strong>80</strong> to the certificate challenge. At home, forward both ports in your router to the computer running Layzure.</p>
      {state.managedWebmailAvailable && <p>For webmail on other devices, also allow public TCP <strong>443</strong> to reach Layzure.</p>}
    </section>
  </>
}

function DirectDNS({ state }: { state: SetupState }) {
  if (!state.dkimRecord) return <Note>Generate a signing key on this machine first. The wizard will show the public DNS value to publish.</Note>
  return <section className="instruction relay-instruction">
    <h2>Authorize this server to send mail</h2>
    <p>In your hosting provider’s control panel, set the reverse DNS (PTR) for <strong>{state.ip}</strong> to <Copy value={state.host!} />.</p>
    <p>In your domain’s DNS dashboard, add these TXT records. If you already have an SPF record, add the <code>ip4:{state.ip}</code> mechanism to it and keep a single SPF record.</p>
    <div className="table-scroll"><table>
      <thead><tr><th>Name</th><th>TXT value</th></tr></thead>
      <tbody>
        <tr><td>@</td><td><Copy value={`v=spf1 ip4:${state.ip} -all`} /></td></tr>
        <tr><td>layzure._domainkey</td><td><Copy value={state.dkimRecord} name="DKIM TXT value" compact /></td></tr>
        <tr><td>_dmarc</td><td><Copy value="v=DMARC1; p=none" /></td></tr>
      </tbody>
    </table></div>
  </section>
}

function Sending({ state, mode, onMode }: { state: SetupState, mode: 'direct' | 'relay', onMode: (mode: 'direct' | 'relay') => void }) {
  return <>
    <Label className="field">
      <span>Delivery method</span>
      <NativeSelect className="w-full" value={mode} onChange={event => onMode(event.target.value as 'direct' | 'relay')}>
        <NativeSelectOption value="direct">Send directly from this server</NativeSelectOption>
        <NativeSelectOption value="relay">Send through an SMTP relay</NativeSelectOption>
      </NativeSelect>
    </Label>
    {mode === 'direct' ? <DirectDNS state={state} /> : <RelaySetup state={state} />}
  </>
}

function RelaySetup({ state }: { state: SetupState }) {
  return <>
    <section className="instruction relay-instruction">
      <h2>Verify your domain with an SMTP relay</h2>
      <p>Choose a relay that allows personal mail on port 587 and can verify <strong>{state.domain}</strong> through DNS. Publish the relay’s SPF and DKIM records before continuing.</p>
      <p>For a new mail domain, add this DMARC TXT record at <code>_dmarc.{state.domain}</code>.</p>
      <Copy value="v=DMARC1; p=none" />
    </section>
    <div className="field-pair">
      <Field label="Relay hostname" name="host" placeholder="smtp.provider.com" defaultValue={state.relayHost} />
      <Field label="DKIM selector" name="selector" placeholder="For example, s1" defaultValue={state.selector} hint="The part before ._domainkey in the relay’s DKIM record." />
    </div>
    <Field label="SMTP username" name="username" autoComplete="off" />
    <Field label="SMTP password" name="password" type="password" autoComplete="new-password" />
  </>
}

function Verify({ state, enableWebmail }: { state: SetupState, enableWebmail: () => void }) {
  const waiting = state.testAddress || state.probeSent
  return <>
    {state.managedWebmailAvailable && <section className="instruction wizard-webmail">
      <h2>Webmail on other devices</h2>
      {state.managedWebmail && state.certExpiry ? (
        <p role="status">Your HTTPS certificate is ready. Webmail opens when you start the mailbox.</p>
      ) : <>
        <p>Allow public TCP ports 80 and 443 to reach Layzure. Certbot will obtain and renew your certificate automatically.</p>
        <Button type="button" variant="outline" onClick={enableWebmail}><ShieldCheckIcon /> Enable HTTPS webmail</Button>
      </>}
    </section>}
    <div className={cn('connection-state', state.probeSeen && 'verified')} role="status">
      {state.probeSeen ? <CheckIcon size={23} weight="bold" /> : <ShieldCheckIcon size={23} />}
      <div>
        <strong>{state.probeSeen ? 'Test message received' : waiting ? 'Waiting for the test message' : 'Ready to test your connection'}</strong>
        <p>{state.probeSeen ? 'An external mail server reached Layzure. You can start your mailbox now.' :
          waiting ? 'This page checks automatically while the message is in transit.' :
          'The test checks that mail can reach your home from the internet.'}</p>
      </div>
    </div>
    {state.testAddress && !state.probeSeen && <section className="instruction">
      <h2>Send a short message to this one-time address</h2>
      <p>Use an existing mailbox on another service, such as Gmail or Outlook. The subject and message can be anything.</p>
      <Copy value={state.testAddress} />
    </section>}
    {!state.probeSeen && <Note>If mail does not arrive, check public TCP port 25 and the sender’s bounce message.</Note>}
  </>
}

function App() {
  const [state, setState] = useState<SetupState>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [selectedMode, setSelectedMode] = useState<'direct' | 'relay'>()
  const mode = selectedMode ?? state?.mode ?? 'direct'
  const directPrepared = state?.mode === 'direct' && !!state.dkimRecord
  const step = state?.step

  async function refresh() { setState(await api<SetupState>('setup')) }

  useEffect(() => {
    refresh().catch((problem: Error) => setError(problem.message))
  }, [])

  useEffect(() => {
    if (step !== 3 && step !== 4) return
    const timer = window.setInterval(() => refresh().catch(() => {}), 3000)
    return () => window.clearInterval(timer)
  }, [step])

  async function run(path: string, body: object) {
    setError('')
    setBusy(true)
    try {
      await api('setup/' + path, body)
      await refresh()
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setBusy(false)
    }
  }

  function next(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (!state || busy) return
    const data = Object.fromEntries(new FormData(event.currentTarget))
    switch (state.step) {
      case 0: void run('identity', data); break
      case 1: void run('network', data); break
      case 2:
        if (mode === 'relay') void run('relay', { ...data, port: '587' })
        else void run(directPrepared ? 'direct/check' : 'direct/prepare', {})
        break
      case 3: void run(state.probeSeen ? 'activate' : 'probe', {}); break
    }
  }

  const buttonText = step === 0 ? 'Continue' : step === 1 ? 'Check DNS' : step === 2 ?
    mode === 'relay' ? 'Check relay' : directPrepared ? 'Check direct delivery' : 'Generate DKIM record' :
    state?.probeSeen ? 'Start mail server' : state?.mode === 'direct' ? 'Prepare connection test' :
    state?.probeSent ? 'Resend test' : 'Send connection test'

  return (
    <>
      <header className="topbar">
        <div className="topbar-inner">
          <div className="brand"><span className="mark"><EnvelopeSimpleIcon aria-hidden weight="bold" /></span>Layzure</div>
          <Appearance />
        </div>
      </header>
      {!state ? (
        <main className="workspace loading">
          <p role={error ? 'alert' : 'status'}>{error || 'Opening Layzure…'}</p>
          {error && <Button variant="outline" onClick={() => location.reload()}>Retry</Button>}
        </main>
      ) : state.step === 4 ? (
        <main className="workspace mailbox-workspace"><Mailbox state={state} /></main>
      ) : (
        <div className="workspace setup-workspace">
          <Sidebar step={state.step} />
          <main className="setup-main">
            <div className="intro">
              <p className="step-count">Step {state.step + 1} of {steps.length}</p>
              <h1>{steps[state.step].name}</h1>
              <p>{introductions[state.step]}</p>
            </div>
            <form onSubmit={next}>
              <Card className="setup-card">
                <CardContent>
                  <fieldset className="setup-fields" key={step} disabled={busy}>
                    {step === 0 && <Identity state={state} />}
                    {step === 1 && <Network state={state} />}
                    {step === 2 && <Sending state={state} mode={mode} onMode={setSelectedMode} />}
                    {step === 3 && <Verify state={state} enableWebmail={() => void run('webmail', {})} />}
                  </fieldset>
                  {error && <Alert className="form-error" variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
                </CardContent>
                <CardFooter className="actions">
                  {step !== 0 && <Button variant="ghost" type="button" disabled={busy} onClick={() => run('back', {})}><ArrowLeftIcon /> Back</Button>}
                  {!(state.testAddress && !state.probeSeen) && <Button className="continue-button" type="submit" disabled={busy}>
                    {busy ? 'Checking…' : buttonText}
                    {busy ? <CircleNotchIcon className="spinner" /> : <ArrowRightIcon />}
                  </Button>}
                </CardFooter>
              </Card>
            </form>
            {step === 0 && <Note>Have access to your domain’s DNS dashboard and your server’s network settings.</Note>}
          </main>
        </div>
      )}
    </>
  )
}

applyAppearance(loadAppearance())
createRoot(document.getElementById('root')!).render(<AppearanceProvider><App /></AppearanceProvider>)
