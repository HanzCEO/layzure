import { useEffect, useRef, useState } from 'react'
import { PaletteIcon, PlugsIcon, TrashIcon, UploadSimpleIcon } from '@phosphor-icons/react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import { api } from './api'
import { AppearanceControls } from './appearance'
import type { Integration, IntegrationCatalog } from './integrations'

export function Plugins() {
  const [catalog, setCatalog] = useState<IntegrationCatalog>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const input = useRef<HTMLInputElement>(null)

  async function refresh() { setCatalog(await api<IntegrationCatalog>('integrations')) }

  useEffect(() => {
    refresh().catch((problem: Error) => setError(problem.message))
  }, [])

  async function save(action: () => Promise<string>) {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      setNotice(await action())
      await refresh()
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setBusy(false)
    }
  }

  async function install(file: File) {
    await save(async () => {
      if (file.size > 8192) throw new Error('Choose a JSON manifest of at most 8 KB.')
      let manifest: unknown
      try {
        manifest = JSON.parse(await file.text())
      } catch {
        throw new Error('Choose a valid JSON integration manifest.')
      }
      if (!manifest || typeof manifest !== 'object' || Array.isArray(manifest)) {
        throw new Error('Choose a valid JSON integration manifest.')
      }
      await api('integrations/install', manifest)
      return 'Mail integration installed.'
    })
  }

  async function remove(plugin: Integration) {
    await save(async () => {
      await api('integrations/remove', { id: plugin.id })
      return `Removed ${plugin.name}.`
    })
  }

  return (
    <div className="mail-settings-grid">
      <Card className="mail-settings-card">
        <CardHeader>
          <h2><PaletteIcon aria-hidden /> Appearance plugins</h2>
          <CardDescription>Import a community theme or change the colors in this browser.</CardDescription>
        </CardHeader>
        <CardContent><AppearanceControls /></CardContent>
      </Card>
      <Card className="mail-settings-card">
        <CardHeader>
          <h2><PlugsIcon aria-hidden /> Mail integrations</h2>
          <CardDescription>Connect other apps through webhook plugins. Use Integrations on a message to choose what to share.</CardDescription>
        </CardHeader>
        <CardContent className="plugin-content">
          <div className="mail-actions">
            <input type="file" aria-label="Integration JSON file" accept=".json,application/json" hidden ref={input} onChange={event => {
              const file = event.target.files?.[0]
              event.target.value = ''
              if (file) void install(file)
            }} />
            <Button variant="outline" disabled={busy} onClick={() => input.current?.click()}><UploadSimpleIcon /> Import integration</Button>
            <a className="theme-example" href="/plugins/personal-notes.json" download>Download an example</a>
          </div>
          {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
          {notice && <p role="status" className="muted">{notice}</p>}
          {!catalog && !error && <p role="status" className="muted">Loading integrations…</p>}
          {catalog?.available.length === 0 && <p className="muted">No mail integrations installed.</p>}
          {!!catalog?.invalid.length && <Alert variant="destructive"><AlertDescription>Review the manifests named {catalog.invalid.join(', ')}.</AlertDescription></Alert>}
          {!!catalog?.available.length && <ul className="plugin-list">
            {catalog.available.map(plugin => <li key={plugin.id}>
              <div className="plugin-name">
                <strong>{plugin.name}</strong>
                {!plugin.imported && <Badge variant="outline">Server managed</Badge>}
              </div>
              {plugin.description && <p className="muted">{plugin.description}</p>}
              <code>{plugin.endpoint}</code>
              {plugin.imported && <Button variant="ghost" size="sm" disabled={busy} onClick={() => void remove(plugin)} aria-label={`Remove ${plugin.name}`}><TrashIcon /> Remove</Button>}
            </li>)}
          </ul>}
        </CardContent>
      </Card>
    </div>
  )
}
