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

export function Integrations({ selection, busy, run }: {
  selection: { password?: string, folder: 'inbox' | 'sent', uid: number, validity: number }
  busy: boolean
  run: (action: () => Promise<void>) => Promise<void>
}) {
  const [catalog, setCatalog] = useState<IntegrationCatalog>()
  const [id, setID] = useState('')
  const [sent, setSent] = useState('')
  const [error, setError] = useState('')
  const chosen = catalog?.available.find(integration => integration.id === id)

  useEffect(() => {
    let mounted = true
    api<IntegrationCatalog>('integrations').then(
      data => { if (mounted) setCatalog(data) },
      (problem: Error) => { if (mounted) setError(problem.message) },
    )
    return () => { mounted = false }
  }, [])

  return (
    <details className="message-tool">
      <summary><PlugsIcon size={17} /> Integrations <CaretDownIcon size={15} /></summary>
      <form className="assistant" onSubmit={event => {
        event.preventDefault()
        if (!chosen) return
        setSent('')
        void run(async () => {
          await api('integrations/send', { ...selection, id: chosen.id, endpoint: chosen.endpoint })
          setSent(`Sent to ${chosen.name}.`)
        })
      }}>
        {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
        {!catalog && !error && <p className="muted" role="status">Looking for installed integrations…</p>}
        {!!catalog?.invalid.length && <Alert variant="destructive"><AlertDescription>Review the integration manifests named {catalog.invalid.join(', ')}</AlertDescription></Alert>}
        {catalog?.available.length === 0 && <p className="muted">Import a mail integration in Plugins to share a message.</p>}
        {!!catalog?.available.length && <>
          <Label className="field"><span>Choose an integration</span>
            <NativeSelect className="w-full" value={id} onChange={event => { setID(event.target.value); setSent('') }} disabled={busy} required>
              <NativeSelectOption value="">Select an installed integration</NativeSelectOption>
              {catalog.available.map(item => <NativeSelectOption key={item.id} value={item.id}>{item.name}</NativeSelectOption>)}
            </NativeSelect>
          </Label>
          {chosen && <div className="mail-actions integration-destination">
            {chosen.description && <p className="muted">{chosen.description}</p>}
            <p className="muted">Share this email’s text and headers with <code>{chosen.endpoint}</code>.</p>
            <Button type="submit" variant="outline" disabled={busy}>Send to integration</Button>
          </div>}
          {sent && <p className="muted" role="status">{sent}</p>}
        </>}
      </form>
    </details>
  )
}
