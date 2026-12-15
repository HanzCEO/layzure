import { GearSixIcon, SparkleIcon } from '@phosphor-icons/react'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import type { SetupState } from './api'

export interface AssistantSettings {
  baseURL: string
  model: string
  apiKey: string
}

export function MailSettings({ state, config, onConfig }: {
  state: SetupState
  config: AssistantSettings
  onConfig: (config: AssistantSettings) => void
}) {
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
          <p className="muted">Use your mailbox password. Client ports are local by default. Your email app must resolve the mail hostname to this machine.</p>
        </CardContent>
      </Card>
      <Card className="mail-settings-card">
        <CardHeader>
          <h2><SparkleIcon aria-hidden /> Mail assistant</h2>
          <CardDescription>Connect an OpenAI-compatible model server for this browser session.</CardDescription>
        </CardHeader>
        <CardContent className="assistant-fields">
          <Label className="field">
            <span>OpenAI-compatible base URL</span>
            <Input type="url" placeholder="http://host.docker.internal:11434/v1" value={config.baseURL} onChange={event => onConfig({ ...config, baseURL: event.target.value })} />
          </Label>
          <Label className="field">
            <span>Model name</span>
            <Input value={config.model} onChange={event => onConfig({ ...config, model: event.target.value })} />
          </Label>
          <Label className="field">
            <span>API key (optional)</span>
            <Input type="password" autoComplete="off" value={config.apiKey} onChange={event => onConfig({ ...config, apiKey: event.target.value })} />
          </Label>
          <p className="muted">Only the message you select is sent to your model server when you ask for a summary or draft.</p>
        </CardContent>
      </Card>
    </div>
  )
}
