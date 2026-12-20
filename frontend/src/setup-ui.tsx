import { useState, type ChangeEventHandler, type ReactNode } from 'react'
import { CheckIcon, CopyIcon, InfoIcon, type Icon } from '@phosphor-icons/react'
import { cn } from '@/lib/utils'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { SetupState } from './api'

type WizardStep = { name: string, subtitle: string, icon: Icon }

export function Sidebar({ steps, step, label = 'Setup' }: { steps: WizardStep[], step: number, label?: string }) {
  return (
    <aside className="sidebar">
      <nav aria-label={label + ' progress'}>
        <p className="sidebar-label">{label}</p>
        <ol className="steps">
          {steps.map(({ name, subtitle, icon: Icon }, index) => (
            <li key={name} className={index === step ? 'current' : index < step ? 'complete' : ''} aria-current={index === step ? 'step' : undefined}>
              <span className="step-icon">{index < step ? <CheckIcon weight="bold" /> : <Icon />}</span>
              <span className="step-text"><strong>{name}</strong><small>{subtitle}</small></span>
            </li>
          ))}
        </ol>
      </nav>
    </aside>
  )
}

export function Copy({ value, name = value, compact = false }: { value: string, name?: string, compact?: boolean }) {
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

export function Note({ children }: { children: ReactNode }) {
  return <Alert className="note" role="note"><InfoIcon aria-hidden /><AlertDescription>{children}</AlertDescription></Alert>
}

export function Field({ label, name, hint, type = 'text', placeholder, defaultValue, autoComplete, maxLength, minLength, onChange }: {
  label: string
  name: string
  hint?: string
  type?: string
  placeholder?: string
  defaultValue?: string
  autoComplete?: string
  maxLength?: number
  minLength?: number
  onChange?: ChangeEventHandler<HTMLInputElement>
}) {
  return (
    <Label className="field">
      <span>{label}</span>
      <Input name={name} type={type} placeholder={placeholder} defaultValue={defaultValue} onChange={onChange} autoComplete={autoComplete} maxLength={maxLength} minLength={minLength} aria-describedby={hint ? name + '-hint' : undefined} required />
      {hint && <small id={name + '-hint'}>{hint}</small>}
    </Label>
  )
}

export function AddressFields({ mailbox, domain }: { mailbox?: string, domain?: string }) {
  return (
    <div className="address-fields" role="group" aria-label="Email address" aria-describedby="address-hint">
      <Label htmlFor="mailbox" className="mailbox-name-label">Mailbox name</Label>
      <Input id="mailbox" name="mailbox" className="mailbox-name-input" placeholder="hello" defaultValue={mailbox} autoComplete="username" autoCapitalize="none" spellCheck={false} required />
      <span className="address-separator" aria-hidden="true">@</span>
      <Label htmlFor="domain" className="mailbox-domain-label">Your domain</Label>
      <Input id="domain" name="domain" className="mailbox-domain-input" placeholder="example.com" defaultValue={domain} autoCapitalize="none" spellCheck={false} required />
      <small id="address-hint">Use a domain or subdomain you can manage in your DNS dashboard.</small>
    </div>
  )
}

export function MailboxPassword({ existing = false }: { existing?: boolean }) {
  return <Field label="Mailbox password" name="password" type="password" autoComplete={existing ? 'current-password' : 'new-password'} minLength={existing ? undefined : 12} maxLength={72} hint={existing ? undefined : 'Use at least 12 characters. Save it in your password manager so you can connect your email apps.'} />
}

export function DirectDNS({ state }: { state: SetupState }) {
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

