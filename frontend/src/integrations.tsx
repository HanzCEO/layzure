import { useEffect, useState } from 'react'
import { CaretDownIcon, PlugsIcon } from '@phosphor-icons/react'
import { api } from './api'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

export interface Integration {
  id: string
  name: string
  description?: string
  endpoint: string
  imported: boolean
}

export interface IntegrationCatalog {
  available: Integration[]
  invalid: string[]
}

interface PluginAction {
  id: string
  digest: string
  name: string
  label: string
}

export function Integrations({ selection, address, busy, run }: {
  selection: { password?: string, folder: 'inbox' | 'sent', uid: number, validity: number }
  address?: string
  busy: boolean
  run: (action: () => Promise<void>) => Promise<void>
}) {
  const [catalog, setCatalog] = useState<IntegrationCatalog>()
  const [actions, setActions] = useState<PluginAction[]>([])
  const [id, setID] = useState('')
  const [sent, setSent] = useState('')
  const [error, setError] = useState('')
  const chosen = catalog?.available.find(integration => `webhook:${integration.id}` === id)
  const action = actions.find(plugin => `plugin:${plugin.id}` === id)
  const hasIntegrations = !!catalog?.available.length || actions.length > 0

  useEffect(() => {
    let mounted = true
    Promise.all([api<IntegrationCatalog>('integrations'), api<PluginAction[]>('plugin-actions')]).then(
      ([data, plugins]) => {
        if (mounted) {
          setCatalog(data)
          setActions(plugins)
        }
      },
      (problem: Error) => { if (mounted) setError(problem.message) },
    )
    return () => { mounted = false }
  }, [])

  return (
    <details className="message-tool">
      <summary><PlugsIcon size={17} /> Integrations <CaretDownIcon size={15} /></summary>
      <form className="assistant" onSubmit={event => {
        event.preventDefault()
        if (!chosen && !action) return
        setSent('')
        void run(async () => {
          if (action) {
            await api('plugin-actions', { ...selection, id: action.id, digest: action.digest }, address)
            setSent(`Ran ${action.label}.`)
          } else if (chosen) {
            await api('integrations/send', { ...selection, id: chosen.id, endpoint: chosen.endpoint }, address)
            setSent(`Sent to ${chosen.name}.`)
          }
        })
      }}>
        {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
        {!catalog && !error && <p className="muted" role="status">Looking for installed integrations…</p>}
        {!!catalog?.invalid.length && <Alert variant="destructive"><AlertDescription>Review the integration manifests named {catalog.invalid.join(', ')}</AlertDescription></Alert>}
        {catalog && !hasIntegrations && <p className="muted">No message integrations are installed.</p>}
        {hasIntegrations && <>
          <Label className="field"><span>Choose an integration</span>
            <NativeSelect className="w-full" value={id} onChange={event => { setID(event.target.value); setSent('') }} disabled={busy} required>
              <NativeSelectOption value="">Select an installed integration</NativeSelectOption>
              {catalog?.available.map(item => <NativeSelectOption key={`webhook:${item.id}`} value={`webhook:${item.id}`}>{item.name}</NativeSelectOption>)}
              {actions.map(item => <NativeSelectOption key={`plugin:${item.id}`} value={`plugin:${item.id}`}>{item.name} · {item.label}</NativeSelectOption>)}
            </NativeSelect>
          </Label>
          {chosen && <div className="mail-actions integration-destination">
            {chosen.description && <p className="muted">{chosen.description}</p>}
            <p className="muted">Share this email’s text and headers with <code>{chosen.endpoint}</code>.</p>
            <Button type="submit" variant="outline" disabled={busy}>Send to integration</Button>
          </div>}
          {action && <div className="mail-actions integration-destination">
            <p className="muted">Run {action.name} on this message.</p>
            <Button type="submit" variant="outline" disabled={busy}>{action.label}</Button>
          </div>}
          {sent && <p className="muted" role="status">{sent}</p>}
        </>}
      </form>
    </details>
  )
}
