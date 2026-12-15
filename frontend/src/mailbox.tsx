import { useState, type FormEvent } from 'react'
import { ArrowClockwiseIcon, EnvelopeSimpleIcon, SparkleIcon } from '@phosphor-icons/react'
import { api, type SetupState } from './api'
import { Integrations } from './integrations'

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
      const response = await api<{ text: string }>('assistant', { ...selection, config, task: submitter?.value || 'summarize' })
      setResult(response.text)
    })
  }

  return (
    <section className="card mailbox">
      <div className="mailbox-heading">
        <h2><EnvelopeSimpleIcon size={21} /> Inbox</h2>
        {inbox && <div className="mail-actions">
          <button className="secondary" type="button" disabled={busy} onClick={() => run(loadInbox)}><ArrowClockwiseIcon /> Refresh</button>
          <button className="secondary" type="button" disabled={busy} onClick={() => {
            setInbox(undefined)
            setMessage(undefined)
            setPassword('')
            setResult('')
            setError('')
          }}>Lock inbox</button>
        </div>}
      </div>
      {!inbox ? <form className="unlock" onSubmit={event => { event.preventDefault(); void run(loadInbox) }}>
        <label className="field"><span>Mailbox password</span>
          <input type="password" autoComplete="current-password" value={password} onChange={event => setPassword(event.target.value)} required disabled={busy || !state.mailOnline} />
        </label>
        <button className="primary" type="submit" disabled={busy || !state.mailOnline}>{busy ? 'Opening…' : 'Open inbox'}</button>
      </form> : inbox.messages.length === 0 ? <p className="muted">Your inbox is empty.</p> : (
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
        {message.text && <form className="assistant" onSubmit={assist}>
          <h3><SparkleIcon size={19} /> Mail assistant</h3>
          <p className="muted">Your selected email’s text and headers are sent to the model server you enter. Use a server you trust. If the server runs on this computer, try <code>http://host.docker.internal:11434/v1</code> and make sure it accepts connections from Docker.</p>
          <fieldset disabled={busy}>
            <label className="field"><span>OpenAI-compatible base URL</span><input type="url" placeholder="http://host.docker.internal:11434/v1" value={config.baseURL} onChange={event => setConfig({ ...config, baseURL: event.target.value })} required /></label>
            <div className="field-pair">
              <label className="field"><span>Model name</span><input value={config.model} onChange={event => setConfig({ ...config, model: event.target.value })} required /></label>
              <label className="field"><span>API key (optional)</span><input type="password" autoComplete="off" value={config.apiKey} onChange={event => setConfig({ ...config, apiKey: event.target.value })} /></label>
            </div>
          </fieldset>
          <div className="mail-actions">
            <button className="secondary" type="submit" value="summarize" disabled={busy}>Summarize email</button>
            <button className="secondary" type="submit" value="draft" disabled={busy}>Draft a reply</button>
          </div>
          {result && <p className="message-body assistant-result" role="status">{result}</p>}
        </form>}
        {inbox && <Integrations key={message.uid} selection={{ password, uid: message.uid, validity: inbox.validity }} busy={busy} run={run} />}
      </article>}
      {error && <p className="error" role="alert">{error}</p>}
    </section>
  )
}
