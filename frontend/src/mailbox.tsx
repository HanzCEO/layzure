import { useState, type FormEvent } from 'react'
import { ArrowClockwiseIcon, CaretDownIcon, LockSimpleIcon, PencilSimpleIcon, SparkleIcon } from '@phosphor-icons/react'
import { api, type SetupState } from './api'
import { Integrations } from './integrations'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Textarea } from '@/components/ui/textarea'

interface Summary {
  uid: number
  subject: string
  from: string
  date: string
  unread: boolean
}

interface Inbox {
  validity: number
  messages: Summary[]
}

interface Message extends Summary {
  text: string
  truncated: boolean
}

function readableDate(date: string) {
  return new Date(date).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
}

export function Mailbox({ state }: { state: SetupState }) {
  const [password, setPassword] = useState('')
  const [inbox, setInbox] = useState<Inbox>()
  const [message, setMessage] = useState<Message>()
  const [config, setConfig] = useState({ baseURL: '', model: '', apiKey: '' })
  const [result, setResult] = useState('')
  const [resultIsDraft, setResultIsDraft] = useState(false)
  const [compose, setCompose] = useState<{ to: string, subject: string, text: string }>()
  const [sendStatus, setSendStatus] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  async function run(action: () => Promise<void>) {
    setError('')
    setBusy(true)
    try { await action() }
    catch (problem) { setError((problem as Error).message) }
    finally { setBusy(false) }
  }

  async function loadInbox() {
    setMessage(undefined)
    setResult('')
    const data = await api<Inbox>('inbox', { password })
    setInbox(data)
  }

  const selection = { password, uid: message?.uid, validity: inbox?.validity }

  function assist(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const submitter = (event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null
    setResult('')
    void run(async () => {
      const task = submitter?.value || 'summarize'
      const response = await api<{ text: string }>('assistant', { ...selection, config, task })
      setResultIsDraft(task === 'draft')
      setResult(response.text)
    })
  }

  return (
    <Card className="mailbox-card">
      <CardHeader className="mailbox-heading">
        <h2>{inbox ? 'Recent messages' : 'Unlock mailbox'}</h2>
        {inbox && <div className="mail-actions">
          <Button variant="outline" type="button" disabled={busy} onClick={() => {
            setSendStatus('')
            setCompose({ to: '', subject: '', text: '' })
          }}><PencilSimpleIcon /> Compose</Button>
          <Button variant="outline" type="button" disabled={busy} onClick={() => run(loadInbox)}><ArrowClockwiseIcon /> Refresh</Button>
          <Button variant="outline" type="button" disabled={busy} onClick={() => {
            setInbox(undefined)
            setMessage(undefined)
            setPassword('')
            setCompose(undefined)
            setSendStatus('')
            setResult('')
            setError('')
          }}><LockSimpleIcon /> Lock inbox</Button>
        </div>}
      </CardHeader>
      <CardContent>
        {sendStatus && <Alert role="status" className="send-status"><AlertDescription>{sendStatus}</AlertDescription></Alert>}
        {compose && <form id="compose" className="compose-message" onSubmit={event => {
          event.preventDefault()
          void run(async () => {
            await api('send', { password, ...compose })
            setCompose(undefined)
            setSendStatus('Message queued for delivery.')
          })
        }}>
          <h3>Compose email</h3>
          <fieldset disabled={busy}>
            <Label className="field"><span>To</span><Input value={compose.to} onChange={event => setCompose({ ...compose, to: event.target.value })} autoFocus required /></Label>
            <Label className="field"><span>Subject</span><Input value={compose.subject} onChange={event => setCompose({ ...compose, subject: event.target.value })} maxLength={240} required /></Label>
            <Label className="field"><span>Message</span><Textarea value={compose.text} onChange={event => setCompose({ ...compose, text: event.target.value })} rows={6} required /></Label>
          </fieldset>
          <div className="actions">
            <Button variant="outline" type="button" disabled={busy} onClick={() => setCompose(undefined)}>Close</Button>
            <Button type="submit" disabled={busy}>Send email</Button>
          </div>
        </form>}
        <div className={message ? 'inbox-body has-reader' : 'inbox-body'}>
          {!inbox ? <form className="unlock" onSubmit={event => { event.preventDefault(); void run(loadInbox) }}>
            <Label className="field"><span>Mailbox password</span>
              <Input type="password" autoComplete="current-password" value={password} onChange={event => setPassword(event.target.value)} required disabled={busy || !state.mailOnline} />
            </Label>
            <Button type="submit" disabled={busy || !state.mailOnline}>{busy ? 'Opening…' : 'Open inbox'}</Button>
          </form> : inbox.messages.length === 0 ? <p className="empty-inbox">Your inbox is empty.</p> : (
            <ul className="messages" aria-label="Recent inbox messages">
              {inbox.messages.map(item => (
                <li key={item.uid}>
                  <button type="button" disabled={busy} aria-pressed={message?.uid === item.uid} onClick={() => run(async () => {
                    setResult('')
                    const data = await api<Message>('message', { ...selection, uid: item.uid })
                    setMessage(data)
                  })}>
                    <span>{item.unread && <i aria-label="Unread" />}<strong>{item.subject || '(No subject)'}</strong><small>{item.from}</small></span>
                    <time dateTime={item.date}>{readableDate(item.date)}</time>
                  </button>
                </li>
              ))}
            </ul>
          )}
          {message && <article className="opened-message">
            <h3>{message.subject || '(No subject)'}</h3>
            <p className="muted">{message.from}</p>
            <p className="message-body">{message.text || 'This message has no readable text. Open it in your email app for the full message.'}</p>
            {message.truncated && <p className="muted">This preview covers part of the message. Open it in your email app to read the rest.</p>}
            {message.text && <details className="message-tool">
              <summary><SparkleIcon size={17} /> Mail assistant <CaretDownIcon size={15} /></summary>
              <form className="assistant" onSubmit={assist}>
                <p className="muted">Your selected email’s text and headers are sent to the model server you enter. Use a server you trust. If the server runs on this computer, try <code>http://host.docker.internal:11434/v1</code> and make sure it accepts connections from Docker.</p>
                <fieldset disabled={busy}>
                  <Label className="field"><span>OpenAI-compatible base URL</span><Input type="url" placeholder="http://host.docker.internal:11434/v1" value={config.baseURL} onChange={event => setConfig({ ...config, baseURL: event.target.value })} required /></Label>
                  <div className="field-pair">
                    <Label className="field"><span>Model name</span><Input value={config.model} onChange={event => setConfig({ ...config, model: event.target.value })} required /></Label>
                    <Label className="field"><span>API key (optional)</span><Input type="password" autoComplete="off" value={config.apiKey} onChange={event => setConfig({ ...config, apiKey: event.target.value })} /></Label>
                  </div>
                </fieldset>
                <div className="mail-actions">
                  <Button variant="outline" type="submit" value="summarize" disabled={busy}>Summarize email</Button>
                  <Button variant="outline" type="submit" value="draft" disabled={busy}>Draft a reply</Button>
                </div>
                {result && <p className="message-body assistant-result" role="status">{result}</p>}
                {result && resultIsDraft && <Button variant="outline" type="button" disabled={busy || !!compose} onClick={() => {
                  const subject = message.subject.replace(/^re:\s*/i, '')
                  setSendStatus('')
                  setCompose({ to: message.from, subject: 'Re: ' + (subject || '(No subject)'), text: result })
                  requestAnimationFrame(() => document.getElementById('compose')?.scrollIntoView({ block: 'start' }))
                }}>Use draft in compose</Button>}
              </form>
            </details>}
            {inbox && <Integrations key={message.uid} selection={{ password, uid: message.uid, validity: inbox.validity }} busy={busy} run={run} />}
          </article>}
        </div>
        {error && <Alert className="form-error" variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
      </CardContent>
    </Card>
  )
}
