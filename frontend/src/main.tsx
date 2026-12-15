import { useEffect, useState } from 'react'
import type { FormEvent, ReactNode } from 'react'
import {
  ArrowLeftIcon, ArrowRightIcon, CheckIcon, CircleNotchIcon, CopyIcon, EnvelopeSimpleIcon,
  GlobeHemisphereWestIcon, HouseLineIcon, InfoIcon, PaperPlaneTiltIcon, ShieldCheckIcon,
} from '@phosphor-icons/react'
import { createRoot } from 'react-dom/client'
import { api, type SetupState } from './api'
import { MailStatus } from './status'
import './styles.scss'

const steps = [
  { name: 'Your mailbox', subtitle: 'Domain and address', icon: EnvelopeSimpleIcon },
  { name: 'Home connection', subtitle: 'Router and DNS', icon: GlobeHemisphereWestIcon },
  { name: 'Sending mail', subtitle: 'SMTP relay and security', icon: PaperPlaneTiltIcon },
  { name: 'Go live', subtitle: 'Connection test', icon: ShieldCheckIcon },
]

const introductions = [
  'Choose the domain and address you’ll use for your personal email.',
  'Point your domain at the computer running Layzure so other mail servers can find it.',
  'Connect a mail relay so your outgoing messages can reach other providers.',
  'Layzure will get a security certificate and send a one-time message through your relay.',
]

function Sidebar({ step }: { step?: number }) {
  return (
    <aside className="sidebar">
      <div className="brand"><span className="mark"><EnvelopeSimpleIcon weight="bold" /></span>layzure</div>
      <nav aria-label="Setup progress">
        <p className="caption">Setup</p>
        <ol className="steps">
          {steps.map(({ name, subtitle, icon: Icon }, index) => (
            <li key={name} className={index === step ? 'current' : step !== undefined && index < step ? 'complete' : ''} aria-current={index === step ? 'step' : undefined}>
              <span className="step-icon">{step !== undefined && index < step ? <CheckIcon weight="bold" /> : <Icon />}</span>
              <span className="step-text"><strong>{name}</strong><small>{subtitle}</small></span>
            </li>
          ))}
        </ol>
      </nav>
      <div className="sidebar-footer"><HouseLineIcon size={19} /> Personal mail at home</div>
    </aside>
  )
}

function Copy({ value }: { value: string }) {
  const [copied, setCopied] = useState(false)
  const [failed, setFailed] = useState(false)
  return (
    <span className="copy">
      <code>{value}</code>
      <button type="button" className="icon-button" aria-label={copied ? 'Copied' : 'Copy ' + value} onClick={async () => {
        try {
          await navigator.clipboard.writeText(value)
          setCopied(true)
          setFailed(false)
          window.setTimeout(() => setCopied(false), 1500)
        } catch {
          setFailed(true)
        }
      }}>{copied ? <CheckIcon /> : <CopyIcon />}</button>
      {failed && <small role="status">Select and copy the text.</small>}
    </span>
  )
}

function Note({ children }: { children: ReactNode }) {
  return <div className="note"><InfoIcon size={20} /><div>{children}</div></div>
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
    <label className="field">
      <span>{label}</span>
      <input name={name} type={type} placeholder={placeholder} defaultValue={defaultValue} autoComplete={autoComplete} maxLength={maxLength} minLength={minLength} aria-describedby={hint ? name + '-hint' : undefined} required />
      {hint && <small id={name + '-hint'}>{hint}</small>}
    </label>
  )
}

function Identity({ state }: { state: SetupState }) {
  return <>
    <Field label="Your domain" name="domain" placeholder="example.com" defaultValue={state.domain} hint="A domain or subdomain you own and can edit in your DNS dashboard." />
    <Field label="Mailbox name" name="mailbox" placeholder="hello" defaultValue={state.mailbox} hint="The part before @ in your new email address." autoComplete="username" />
    <Field label="Mailbox password" name="password" type="password" autoComplete="new-password" minLength={12} maxLength={72} hint="Use at least 12 characters. Save it in your password manager so you can connect your email apps." />
  </>
}

function Network({ state }: { state: SetupState }) {
  const [ip, setIP] = useState(state.ip ?? '')
  return <>
    <label className="field">
      <span>Your home’s public IPv4 address</span>
      <input name="ip" value={ip} onChange={event => setIP(event.target.value)} placeholder="Enter the address from your router" aria-describedby="ip-hint" required />
      <small id="ip-hint">Look for “Internet IP” or “WAN IPv4” in your router. If your ISP uses CGNAT, ask for a public IPv4 address.</small>
    </label>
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
      <h2>Forward two ports on your router</h2>
      <p>Open Port Forwarding and send TCP <strong>25</strong> and TCP <strong>80</strong> to the local IP of the computer running Layzure. Reserve that local IP in the router so forwarding survives a reboot.</p>
    </section>
  </>
}

function Sending({ state }: { state: SetupState }) {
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

function Verify({ state }: { state: SetupState }) {
  return <>
    <div className={'connection-state' + (state.probeSeen ? ' verified' : '')} role="status">
      {state.probeSeen ? <CheckIcon size={23} weight="bold" /> : <ShieldCheckIcon size={23} />}
      <div>
        <strong>{state.probeSeen ? 'Test message received' : state.probeSent ? 'Waiting for the test message' : 'Ready to test your connection'}</strong>
        <p>{state.probeSeen ? 'Your home server is reachable from your relay. You can start your mailbox now.' :
          state.probeSent ? 'This page checks automatically while the message is in transit.' :
          'The test checks that mail can reach your home from the internet.'}</p>
      </div>
    </div>
    <Note>If the test stays pending, check the relay’s delivery log, TCP port 25 forwarding, and your ISP’s incoming mail policy. If your provider blocks incoming port 25, ask them to open it before trying again.</Note>
  </>
}

function App() {
  const [state, setState] = useState<SetupState>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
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
      case 2: void run('relay', { ...data, port: '587' }); break
      case 3: void run(state.probeSeen ? 'activate' : 'probe', {}); break
    }
  }

  return (
    <div className="shell">
      <Sidebar step={step} />
      <main>
        <header className="topbar"><span>Personal mail server</span><span className="indicator"><i />{step === 4 ? 'Setup complete' : 'Initial setup'}</span></header>
        <div className="content">
          {!state ? <div className="loading" role="status">{error || 'Opening Layzure…'}{error && <button className="secondary" onClick={() => location.reload()}>Retry</button>}</div> :
            step === 4 ? <MailStatus state={state} /> :
            <>
              <div className="intro">
                <p className="caption">Step {state.step + 1} of {steps.length}</p>
                <h1>{steps[state.step].name}</h1>
                <p>{introductions[state.step]}</p>
              </div>
              <form onSubmit={next} className="card">
                <fieldset key={step} disabled={busy}>
                  {step === 0 && <Identity state={state} />}
                  {step === 1 && <Network state={state} />}
                  {step === 2 && <Sending state={state} />}
                  {step === 3 && <Verify state={state} />}
                </fieldset>
                {error && <p className="error" role="alert">{error}</p>}
                <div className="actions">
                  {step !== 0 && <button className="secondary" type="button" disabled={busy} onClick={() => run('back', {})}><ArrowLeftIcon /> Back</button>}
                  <button className="primary" type="submit" disabled={busy}>
                    {busy ? 'Checking…' : step === 0 ? 'Continue' : step === 1 ? 'Check DNS' : step === 2 ? 'Check relay' : state.probeSeen ? 'Start mail server' : state.probeSent ? 'Resend test' : 'Send connection test'}
                    {busy ? <CircleNotchIcon className="spinner" /> : <ArrowRightIcon weight="bold" />}
                  </button>
                </div>
              </form>
              {step === 0 && <Note>You’ll also need access to your home router and an SMTP relay account. Layzure will guide you through each one.</Note>}
            </>}
        </div>
      </main>
    </div>
  )
}

createRoot(document.getElementById('root')!).render(<App />)
