import { useEffect, useRef, useState } from 'react'
import type { ComponentProps, FormEvent } from 'react'
import { MagnifyingGlassIcon, SparkleIcon } from '@phosphor-icons/react'
import { api } from './api'
import type { MailFolder, Message, MessagePage } from './mailbox'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'

interface AgentSettings {
  baseURL: string
  model: string
  hasAPIKey: boolean
}

export interface AgentSelection {
  folder: MailFolder
  validity: number
  message: Message
}

export function AgentWorkspace(props: Omit<ComponentProps<typeof MailAgent>, 'ready'>) {
  const [settings, setSettings] = useState<AgentSettings>()
  return <>
    <AgentConnection settings={settings} onSaved={setSettings} />
    <MailAgent {...props} ready={!!settings?.baseURL && !!settings.model} />
  </>
}

function AgentConnection({ settings, onSaved }: {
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
  const serverChanged = settings?.baseURL !== baseURL.trim()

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

function MailAgent({ active, password, ready, folder, selected, onFolder, onSelect, onDraft }: {
  active: boolean
  password?: string
  ready: boolean
  folder: MailFolder
  selected?: AgentSelection
  onFolder: (folder: MailFolder) => void
  onSelect: (selection?: AgentSelection) => void
  onDraft: (message: Message, text: string) => void
}) {
  const [list, setList] = useState<{ folder: MailFolder, page: MessagePage }>()
  const [draftQuery, setDraftQuery] = useState('')
  const [query, setQuery] = useState('')
  const [searching, setSearching] = useState(false)
  const [opening, setOpening] = useState(false)
  const [error, setError] = useState('')
  const selectionRequest = useRef(0)

  useEffect(() => {
    setOpening(false)
    return () => { selectionRequest.current++ }
  }, [active, folder, password])

  useEffect(() => {
    if (!active) return
    let mounted = true
    setSearching(true)
    setError('')
    api<MessagePage>('inbox', { password, folder, query }).then(
      page => { if (mounted) setList({ folder, page }) },
      (problem: Error) => { if (mounted) setError(problem.message) },
    ).finally(() => { if (mounted) setSearching(false) })
    return () => { mounted = false }
  }, [active, folder, password, query])

  const page = list?.folder === folder ? list.page : undefined
  const visible = selected?.folder === folder ? selected : undefined
  const isOutsideResults = !!visible && !page?.messages.some(message => message.uid === visible.message.uid)

  async function selectMessage(value: string) {
    if (!value) {
      onSelect(undefined)
      return
    }
    const uid = Number(value)
    if (!page || uid === visible?.message.uid) return
    const request = ++selectionRequest.current
    setOpening(true)
    setError('')
    try {
      const message = await api<Message>('message', { password, folder, uid, validity: page.validity })
      if (request === selectionRequest.current) onSelect({ folder, validity: page.validity, message })
    } catch (problem) {
      if (request === selectionRequest.current) setError((problem as Error).message)
    } finally {
      if (request === selectionRequest.current) setOpening(false)
    }
  }

  return (
    <Card className="mail-settings-card">
      <CardHeader>
        <h2>Work with an email</h2>
        <CardDescription>Choose an email to summarize or draft a reply for review.</CardDescription>
      </CardHeader>
      <CardContent className="assistant-fields">
        <form className="agent-picker" onSubmit={event => {
          event.preventDefault()
          setQuery(draftQuery.trim())
        }}>
          <Label className="field">
            <span>Folder</span>
            <NativeSelect className="w-full" value={folder} disabled={opening} onChange={event => {
              onFolder(event.target.value as MailFolder)
              onSelect(undefined)
            }}>
              <NativeSelectOption value="inbox">Inbox</NativeSelectOption>
              <NativeSelectOption value="sent">Sent</NativeSelectOption>
            </NativeSelect>
          </Label>
          <Label className="field">
            <span>Find an email</span>
            <Input type="search" placeholder="Subject, sender, or recipient" value={draftQuery} onChange={event => setDraftQuery(event.target.value)} maxLength={240} />
          </Label>
          <Button variant="outline" type="submit" disabled={searching}><MagnifyingGlassIcon /> Search</Button>
        </form>
        <Label className="field">
          <span>Email</span>
          <NativeSelect className="w-full" value={visible?.message.uid.toString() ?? ''} disabled={searching || opening} onChange={event => void selectMessage(event.target.value)}>
            <NativeSelectOption value="">{searching ? 'Loading emails…' : page?.messages.length ? 'Select an email' : 'No matching emails'}</NativeSelectOption>
            {isOutsideResults && <NativeSelectOption value={visible.message.uid}>{visible.message.subject || '(No subject)'}</NativeSelectOption>}
            {page?.messages.map(message => <NativeSelectOption key={message.uid} value={message.uid}>{message.subject || '(No subject)'}</NativeSelectOption>)}
          </NativeSelect>
        </Label>
        {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
        {visible && <AgentActions key={`${visible.folder}-${visible.validity}-${visible.message.uid}`} password={password} ready={ready} selected={visible} onDraft={onDraft} />}
      </CardContent>
    </Card>
  )
}

function AgentActions({ password, ready, selected, onDraft }: {
  password?: string
  ready: boolean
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
      const response = await api<{ text: string }>('assistant', { password, folder, validity, uid: message.uid, task })
      setResult({ text: response.text, task })
    } catch (problem) {
      setError((problem as Error).message)
    } finally {
      setTaskRunning(false)
    }
  }

  return (
    <section className="agent-preview">
      <h3>{message.subject || '(No subject)'}</h3>
      <p className="muted">{folder === 'sent' ? 'To ' + (message.to || 'Unknown recipient') : message.from}</p>
      <p className="message-body">{message.text || 'This message has no readable text.'}</p>
      {message.truncated && <p className="muted">The agent can use the text preview shown here.</p>}
      {message.text && <p className="muted">{ready ? 'These actions share the selected email with your saved model server.' : 'Save a model server URL and model name to use the agent.'}</p>}
      {message.text && <div className="mail-actions">
        <Button variant="outline" disabled={!ready || taskRunning} onClick={() => void assist('summarize')}>Summarize email</Button>
        {folder === 'inbox' && <Button variant="outline" disabled={!ready || taskRunning} onClick={() => void assist('draft')}>Draft a reply</Button>}
      </div>}
      {taskRunning && <p className="muted" role="status">Waiting for the model server…</p>}
      {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
      {result && <div className="agent-result">
        <h3>{result.task === 'draft' ? 'Reply draft' : 'Summary'}</h3>
        <p className="message-body assistant-result" role="status">{result.text}</p>
        {result.task === 'draft' && <Button onClick={() => onDraft(message, result.text)}>Use draft in compose</Button>}
      </div>}
    </section>
  )
}
