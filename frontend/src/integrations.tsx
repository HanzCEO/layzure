import { useEffect, useState } from 'react'
import { PlugsIcon } from '@phosphor-icons/react'
import { api } from './api'

interface Integration {
  id: string
  name: string
  description?: string
  endpoint: string
}

interface Catalog {
  available: Integration[]
  invalid: string[]
}

export function Integrations({ selection, busy, run }: {
  selection: { password: string, uid: number, validity: number }
  busy: boolean
  run: (action: () => Promise<void>) => Promise<void>
}) {
  const [catalog, setCatalog] = useState<Catalog>()
  const [id, setID] = useState('')
  const [sent, setSent] = useState('')
  const [error, setError] = useState('')
  const chosen = catalog?.available.find(integration => integration.id === id)

  useEffect(() => {
    let mounted = true
    api<Catalog>('integrations').then(
      data => { if (mounted) setCatalog(data) },
      (problem: Error) => { if (mounted) setError(problem.message) },
    )
    return () => { mounted = false }
  }, [])

  return (
    <form className="assistant" onSubmit={event => {
      event.preventDefault()
      if (!chosen) return
      setSent('')
      void run(async () => {
        await api('integrations/send', { ...selection, id: chosen.id, endpoint: chosen.endpoint })
        setSent(`Sent to ${chosen.name}.`)
      })
    }}>
      <h3><PlugsIcon size={19} /> Integrations</h3>
      {error && <p className="error" role="alert">{error}</p>}
      {!catalog && !error && <p className="muted" role="status">Looking for installed integrations…</p>}
      {!!catalog?.invalid.length && <p className="error" role="alert">Check these integration manifests: {catalog.invalid.join(', ')}.</p>}
      {catalog?.available.length === 0 && <p className="muted">Add a compatible manifest to Layzure’s integrations folder and refresh this page.</p>}
      {!!catalog?.available.length && <>
        <label className="field"><span>Choose an integration</span>
          <select value={id} onChange={event => { setID(event.target.value); setSent('') }} disabled={busy} required>
            <option value="">Select an installed integration</option>
            {catalog.available.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
          </select>
        </label>
        {chosen && <div className="mail-actions integration-destination">
          {chosen.description && <p className="muted">{chosen.description}</p>}
          <p className="muted">Share this email’s text and headers with <code>{chosen.endpoint}</code>.</p>
          <button type="submit" className="secondary" disabled={busy}>Send to integration</button>
        </div>}
        {sent && <p className="muted" role="status">{sent}</p>}
      </>}
    </form>
  )
}
