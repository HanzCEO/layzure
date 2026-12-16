import { useEffect, useRef, useState } from 'react'
import { ArrowClockwiseIcon, PaletteIcon, PlugsIcon, TrashIcon, UploadSimpleIcon } from '@phosphor-icons/react'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { api } from './api'
import { AppearanceControls } from './appearance'
import type { IntegrationCatalog } from './integrations'

interface Plugin {
  id: string
  name: string
  version: string
  description?: string
  browser?: string
  repository?: string
  autoUpdate: boolean
  updateError?: string
  jobs?: { id: string, schedule: string }[]
  scheduled?: Record<string, { nextRun: string, lastRun?: string, result?: string }>
}

async function uploadPlugin(file: File, id?: string) {
  if (file.size > 25 * 1024 * 1024) throw new Error('Choose a ZIP up to 25 MiB.')
  const path = id ? `/api/plugins/${encodeURIComponent(id)}/zip` : '/api/plugins/zip'
  const response = await fetch(path, { method: 'POST', headers: { 'Content-Type': 'application/zip' }, body: file })
  if (!response.ok) {
    const failure = await response.json().catch(() => ({}))
    throw new Error(failure.error ?? 'Could not upload the plugin.')
  }
  return response.json() as Promise<Plugin>
}

function dateLabel(date: string) {
  return new Date(date).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
}

export function Plugins({ admin }: { admin: boolean }) {
  return (
    <div className="mail-settings-grid">
      {admin && <PluginManager />}
      <Card className="mail-settings-card">
        <CardHeader>
          <h2><PaletteIcon aria-hidden /> Appearance</h2>
          <CardDescription>Import a community theme or change the colors in this browser.</CardDescription>
        </CardHeader>
        <CardContent><AppearanceControls /></CardContent>
      </Card>
    </div>
  )
}

function PluginManager() {
  const [plugins, setPlugins] = useState<Plugin[]>()
  const [legacy, setLegacy] = useState<IntegrationCatalog>()
  const [repository, setRepository] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [reload, setReload] = useState(false)
  const fileInput = useRef<HTMLInputElement>(null)
  const replacement = useRef<Plugin | undefined>(undefined)

  async function refresh() {
    await Promise.all([
      api<Plugin[]>('plugins').then(setPlugins),
      api<IntegrationCatalog>('integrations').then(setLegacy).catch(() => setLegacy(undefined)),
    ])
  }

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

  function selectZIP(plugin?: Plugin) {
    replacement.current = plugin
    fileInput.current?.click()
  }

  return (
    <Card className="mail-settings-card">
      <CardHeader>
        <h2><PlugsIcon aria-hidden /> Server plugins</h2>
        <CardDescription>Install from a ZIP or a public GitHub repository. Plugins run with Layzure’s access to the server and mailbox.</CardDescription>
      </CardHeader>
      <CardContent className="plugin-content">
        <form className="plugin-content" onSubmit={event => {
          event.preventDefault()
          if (busy) return
          void save(async () => {
            const plugin = await api<Plugin>('plugins/repository', { url: repository })
            if (plugin.browser) setReload(true)
            setRepository('')
            return `Installed ${plugin.name}.`
          })
        }}>
          <Label className="field"><span>GitHub repository URL</span>
            <Input type="url" placeholder="https://github.com/owner/repository" required value={repository} disabled={busy} onChange={event => setRepository(event.target.value)} />
          </Label>
          <div className="mail-actions">
            <Button type="submit" disabled={busy}>Install from GitHub</Button>
            <Button variant="outline" type="button" disabled={busy} onClick={() => selectZIP()}><UploadSimpleIcon /> Upload ZIP</Button>
            <Button variant="ghost" type="button" disabled={busy} onClick={() => void save(async () => '')}><ArrowClockwiseIcon /> Refresh</Button>
          </div>
        </form>
        <input ref={fileInput} type="file" aria-label="Plugin ZIP file" accept=".zip,application/zip" hidden onChange={event => {
          const file = event.target.files?.[0]
          const current = replacement.current
          event.target.value = ''
          if (!file) return
          void save(async () => {
            const installed = await uploadPlugin(file, current?.id)
            if (current?.browser || installed.browser) setReload(true)
            return current ? `Updated ${installed.name}.` : `Installed ${installed.name}.`
          })
        }} />
        {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
        {notice && <p role="status" className="muted">{notice}</p>}
        {reload && <Button variant="outline" onClick={() => window.location.reload()}>Reload to apply browser changes</Button>}
        {!plugins && !error && <p role="status" className="muted">Loading plugins…</p>}
        {plugins?.length === 0 && <p className="muted">No packages installed.</p>}
        {!!plugins?.length && <ul className="plugin-list">
          {plugins.map(plugin => <li key={plugin.id}>
            <div className="plugin-name"><strong>{plugin.name}</strong><span className="muted">{plugin.version}</span></div>
            {plugin.description && <p className="muted">{plugin.description}</p>}
            {plugin.repository && <a className="theme-example" href={plugin.repository} target="_blank" rel="noreferrer">{plugin.repository}</a>}
            <Label className="plugin-toggle"><input type="checkbox" role="switch" checked={plugin.autoUpdate} disabled={busy || !plugin.repository} onChange={event => {
              const enabled = event.target.checked
              void save(async () => {
                await api('plugins/automatic', { id: plugin.id, enabled })
                return enabled ? `Automatic updates enabled for ${plugin.name}.` : `${plugin.name} updates manually.`
              })
            }} /> Automatic updates <span className="sr-only">for {plugin.name}</span></Label>
            {!plugin.repository && <p className="muted">Upload a replacement ZIP to update this package.</p>}
            {plugin.updateError && <Alert variant="destructive"><AlertDescription>{plugin.updateError}</AlertDescription></Alert>}
            <div className="mail-actions">
              {plugin.repository && <Button variant="outline" size="sm" disabled={busy} onClick={() => void save(async () => {
                const result = await api<{ updated: boolean, browserChanged: boolean }>('plugins/update', { id: plugin.id })
                if (result.browserChanged) setReload(true)
                return result.updated ? `Updated ${plugin.name}.` : `${plugin.name} is up to date.`
              })}>Update now</Button>}
              <Button variant="outline" size="sm" disabled={busy} onClick={() => selectZIP(plugin)}>Replace ZIP</Button>
              <Button variant="ghost" size="sm" disabled={busy} onClick={() => void save(async () => {
                await api('plugins/remove', { id: plugin.id })
                if (plugin.browser) setReload(true)
                return `Removed ${plugin.name}.`
              })} aria-label={`Remove ${plugin.name}`}><TrashIcon /> Remove</Button>
            </div>
            {!!plugin.jobs?.length && <div className="plugin-jobs">
              <h3>Scheduled jobs</h3>
              <ul>{plugin.jobs.map(job => {
                const status = plugin.scheduled?.[job.id]
                return <li key={job.id}>
                  <span>{job.id} <code>{job.schedule} UTC</code></span>
                  {status?.nextRun && <span className="muted">Next run {dateLabel(status.nextRun)}</span>}
                  {status?.lastRun && <span className="muted">Last run {dateLabel(status.lastRun)} · {status.result}</span>}
                </li>
              })}</ul>
            </div>}
          </li>)}
        </ul>}
        {!!legacy?.invalid.length && <Alert variant="destructive"><AlertDescription>Review webhook manifests named {legacy.invalid.join(', ')}.</AlertDescription></Alert>}
        {!!legacy?.available.length && <div className="plugin-jobs">
          <h3>Existing webhooks</h3>
          <ul>{legacy.available.map(item => <li key={item.id}>
            <strong>{item.name}</strong>
            <code>{item.endpoint}</code>
            {item.imported && <Button variant="ghost" size="sm" disabled={busy} onClick={() => void save(async () => {
              await api('integrations/remove', { id: item.id })
              return `Removed ${item.name}.`
            })} aria-label={`Remove ${item.name}`}><TrashIcon /> Remove</Button>}
          </li>)}</ul>
        </div>}
      </CardContent>
    </Card>
  )
}
