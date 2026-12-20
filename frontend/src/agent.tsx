import { useEffect, useRef, useState } from 'react'
import type { FormEvent } from 'react'
import { SparkleIcon } from '@phosphor-icons/react'
import { api } from './api'
import type { MailFolder, Message } from './mailbox'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'

export interface AgentSettings {
  baseURL: string
  model: string
  hasAPIKey: boolean
}

interface AgentSelection {
  folder: MailFolder
  validity: number
  message: Message
}

export function AgentConnection({ settings, onSaved }: {
  settings?: AgentSettings
  onSaved: (settings: AgentSettings) => void
}) {
  const [baseURL, setBaseURL] = useState('')
  const [model, setModel] = useState('')
  const [apiKey, setAPIKey] = useState('')
  const [removeAPIKey, setRemoveAPIKey] = useState(false)
  const [attempt, setAttempt] = useState(0)
  const [saving, setSaving] = useState(false)
  const [saved, setSaved] = useState(false)
  const [error, setError] = useState('')
  const active = useRef(false)
  const serverChanged = settings?.baseURL !== baseURL.trim()

  useEffect(() => {
    active.current = true
    return () => { active.current = false }
  }, [])

  useEffect(() => {
    let mounted = true
    api<AgentSettings>('assistant/settings').then(value => {
      if (!mounted) return
      setBaseURL(value.baseURL)
      setModel(value.model)
      onSaved(value)
    }, (problem: Error) => {
      if (mounted) setError(problem.message)
    })
    return () => { mounted = false }
  }, [attempt, onSaved])

  async function save(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    if (saving) return
    setError('')
    setSaved(false)
    setSaving(true)
    try {
      const value = await api<AgentSettings>('assistant/settings', {
        baseURL: baseURL.trim(),
        model: model.trim(),
        apiKey: removeAPIKey ? '' : apiKey || undefined,
      })
      if (!active.current) return
      setBaseURL(value.baseURL)
      setModel(value.model)
      setAPIKey('')
      setRemoveAPIKey(false)
      setSaved(true)
      onSaved(value)
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setSaving(false)
    }
  }

  return (
    <Card className="mail-settings-card">
      <CardHeader>
        <h2><SparkleIcon aria-hidden /> Model connection</h2>
        <CardDescription>Use any OpenAI-compatible server that supports Chat Completions. Layzure saves this connection on your server.</CardDescription>
      </CardHeader>
      <CardContent className="assistant-fields">
        {settings ? (
          <form onSubmit={event => void save(event)} onChange={() => setSaved(false)}>
            <fieldset className="assistant-fields" disabled={saving}>
              <Label className="field">
                <span>OpenAI-compatible base URL</span>
                <Input type="url" placeholder="http://host.docker.internal:11434/v1" value={baseURL} onChange={event => setBaseURL(event.target.value)} />
              </Label>
              <Label className="field">
                <span>Model name</span>
                <Input value={model} onChange={event => setModel(event.target.value)} />
              </Label>
              <Label className="field">
                <span>API key (optional)</span>
                <Input type="password" autoComplete="new-password" placeholder={settings.hasAPIKey && !serverChanged ? 'API key saved' : undefined} value={apiKey} disabled={removeAPIKey} onChange={event => setAPIKey(event.target.value)} />
              </Label>
              {settings.hasAPIKey && <Label>
                <input type="checkbox" checked={removeAPIKey} onChange={event => setRemoveAPIKey(event.target.checked)} />
                Remove saved API key
              </Label>}
              {settings.hasAPIKey && serverChanged && <p className="muted">Saving a different server URL clears the previous API key.</p>}
              <div className="mail-actions">
                <Button type="submit">{saving ? 'Saving…' : 'Save connection'}</Button>
                {saved && <span className="muted" role="status">Connection saved.</span>}
              </div>
            </fieldset>
          </form>
        ) : error ? (
          <div className="mail-actions"><Button variant="outline" onClick={() => {
            setError('')
            setAttempt(value => value + 1)
          }}>Retry</Button></div>
        ) : <p className="muted" role="status">Loading model connection…</p>}
        {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
      </CardContent>
    </Card>
  )
}

export function AgentActions({ address, password, busy, selected, onDraft }: {
  address?: string
  password?: string
  busy: boolean
  selected: AgentSelection
  onDraft: (message: Message, text: string) => void
}) {
  const [result, setResult] = useState<{ text: string, task: 'summarize' | 'draft' }>()
  const [taskRunning, setTaskRunning] = useState(false)
  const [error, setError] = useState('')
  const { message, validity, folder } = selected

  async function assist(task: 'summarize' | 'draft') {
    setTaskRunning(true)
    setError('')
    setResult(undefined)
    try {
      const response = await api<{ text: string }>('assistant', { password, folder, validity, uid: message.uid, task }, address)
      setResult({ text: response.text, task })
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setTaskRunning(false)
    }
  }

  return (
    <>
      <p className="muted">These actions share the email with your saved model server.</p>
      <div className="reader-actions">
        <Button variant="outline" disabled={busy || taskRunning} onClick={() => void assist('summarize')}>Summarize email</Button>
        {folder === 'inbox' && <Button variant="outline" disabled={busy || taskRunning} onClick={() => void assist('draft')}>Draft a reply</Button>}
      </div>
      {taskRunning && <p className="muted" role="status">Waiting for the model server…</p>}
      {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
      {result && <div className="agent-result">
        <h3>{result.task === 'draft' ? 'Reply draft' : 'Summary'}</h3>
        <p className="message-body assistant-result" role="status">{result.text}</p>
        {result.task === 'draft' && <Button disabled={busy} onClick={() => onDraft(message, result.text)}>Use draft in compose</Button>}
      </div>}
    </>
  )
}
