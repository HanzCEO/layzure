import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import {
  ArrowLeftIcon, ArrowRightIcon, CheckIcon, CircleNotchIcon, EnvelopeSimpleIcon,
  GlobeHemisphereWestIcon, PaperPlaneTiltIcon, ShieldCheckIcon,
} from '@phosphor-icons/react'
import { createRoot } from 'react-dom/client'
import { api, type Domains, type SetupState } from './api'
import { Mailbox } from './mailbox'
import { DomainWizard } from './domains'
import { AddressFields, Copy, DirectDNS, Field, MailboxPassword, Note, Sidebar } from './setup-ui'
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

function Identity({ state }: { state: SetupState }) {
  return <>
    <AddressFields mailbox={state.mailbox} domain={state.domain} />
    <MailboxPassword />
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
  const [domains, setDomains] = useState<Domains>()
  const [domainsError, setDomainsError] = useState('')
  const [domainWizardOpen, setDomainWizardOpen] = useState(false)
  const [activeAddress, setActiveAddress] = useState<string>()
  const [selectedMode, setSelectedMode] = useState<'direct' | 'relay'>()
  const mode = selectedMode ?? state?.mode ?? 'direct'
  const directPrepared = state?.mode === 'direct' && !!state.dkimRecord
  const step = state?.step
  const canManageDomains = state?.step === 4 && (!state.webmail || state.canManageDomains === true)
  const canViewDomains = state?.step === 4 && (!state.webmail || state.canManageDomains === true || (state.adminDomains?.length ?? 0) > 0)
  const showDomainWizard = canManageDomains && domainWizardOpen && !!domains
  const setupRequest = useRef(0)

  async function refresh() {
    const request = ++setupRequest.current
    const result = await api<SetupState>('setup')
    if (request === setupRequest.current) setState(result)
  }

  useEffect(() => {
    refresh().catch((problem: Error) => setError(problem.message))
  }, [])

  async function refreshDomains() {
    setDomainsError('')
    try {
      const current = await api<Domains>('domains')
      setDomains(current)
      return current
    } catch (problem) {
      setDomainsError((problem as Error).message)
      throw problem
    }
  }

  useEffect(() => {
    if (canViewDomains) void refreshDomains().catch(() => {})
    else {
      setDomains(undefined)
      setDomainsError('')
      setDomainWizardOpen(false)
    }
  }, [canViewDomains])

  const waitingForMail = step === 4 && !state?.mailOnline
  useEffect(() => {
    if (step !== 3 && !waitingForMail) return
    const timer = window.setInterval(() => refresh().catch(() => {}), 3000)
    return () => window.clearInterval(timer)
  }, [step, waitingForMail])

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
        <>
          <main className="workspace mailbox-workspace" hidden={showDomainWizard}>
            <Mailbox key={state.webmail ? 'webmail' : activeAddress ?? state.address}
              state={state.webmail || !activeAddress ? state : { ...state, address: activeAddress }}
              domains={domains} domainsError={domainsError} reloadDomains={() => void refreshDomains().catch(() => {})}
              onSelectMailbox={setActiveAddress} onAddDomain={() => setDomainWizardOpen(true)}
              onSessionChange={() => void refresh().catch(() => {})} />
          </main>
          {showDomainWizard && <DomainWizard state={state} draft={domains.draft} refresh={refreshDomains}
            onClose={() => setDomainWizardOpen(false)} onOpenMailbox={address => {
              setActiveAddress(address)
              setDomainWizardOpen(false)
            }} />}
        </>
      ) : (
        <div className="workspace setup-workspace">
          <Sidebar steps={steps} step={state.step} />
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
