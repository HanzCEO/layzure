import { useRef, useState } from 'react'
import {
  ArrowClockwiseIcon, CaretDownIcon, CaretLeftIcon, CaretRightIcon, GearSixIcon,
  LockSimpleIcon, MagnifyingGlassIcon, PaperPlaneTiltIcon, PencilSimpleIcon,
  SparkleIcon, TrayIcon, XIcon,
} from '@phosphor-icons/react'
import { api, type SetupState } from './api'
import { Integrations } from './integrations'
import { MailSettings, type AssistantSettings } from './mail-settings'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'

export type MailFolder = 'inbox' | 'sent'
type MailTab = MailFolder | 'settings'

interface Summary {
  uid: number
  subject: string
  from: string
  to: string
  date: string
  unread: boolean
}

interface MessagePage {
  validity: number
  messages: Summary[]
  hasOlder: boolean
}

interface Message extends Summary {
  text: string
  truncated: boolean
}

interface OutgoingMessage {
  to: string
  subject: string
  text: string
}

function readableDate(date: string) {
  return new Date(date).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
}

export function Mailbox({ state }: { state: SetupState }) {
  const [tab, setTab] = useState<MailTab>('inbox')
  const [folder, setFolder] = useState<MailFolder>('inbox')
  const [password, setPassword] = useState('')
  const [unlocked, setUnlocked] = useState(false)
  const [messages, setMessages] = useState<MessagePage>()
  const [message, setMessage] = useState<Message>()
  const [query, setQuery] = useState('')
  const [searchDraft, setSearchDraft] = useState('')
  const [page, setPage] = useState(0)
  const [config, setConfig] = useState<AssistantSettings>({ baseURL: '', model: '', apiKey: '' })
  const [result, setResult] = useState<{ text: string, isDraft: boolean }>()
  const [compose, setCompose] = useState<OutgoingMessage>()
  const [sendStatus, setSendStatus] = useState<{ text: string, warning?: boolean }>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const reader = useRef<HTMLElement>(null)

  async function run(action: () => Promise<void>) {
    setError('')
    setBusy(true)
    try { await action() }
    catch (problem) { setError((problem as Error).message) }
    finally { setBusy(false) }
  }

  async function loadFolder(target: MailFolder, search = '', index = 0) {
    const data = await api<MessagePage>('inbox', { password, folder: target, query: search, page: index })
    setMessages(data)
    setMessage(undefined)
    setResult(undefined)
    setQuery(search)
    setSearchDraft(search)
    setPage(index)
    setUnlocked(true)
  }

  function changeTab(next: MailTab) {
    if (busy || tab === next) return
    setTab(next)
    setError('')
    if (next === 'settings' || folder === next) return
    setFolder(next)
    setMessages(undefined)
    setMessage(undefined)
    setResult(undefined)
    setQuery('')
    setSearchDraft('')
    setPage(0)
    if (unlocked) void run(() => loadFolder(next))
  }

  function lock() {
    setUnlocked(false)
    setPassword('')
    setConfig(settings => ({ ...settings, apiKey: '' }))
    setMessages(undefined)
    setMessage(undefined)
    setCompose(undefined)
    setSendStatus(undefined)
    setResult(undefined)
    setError('')
    setQuery('')
    setSearchDraft('')
    setPage(0)
  }

  const folderLabel = folder === 'sent' ? 'Sent' : 'Inbox'
  const selection = { password, folder, uid: message?.uid, validity: messages?.validity }
  const modelReady = !!config.baseURL.trim() && !!config.model.trim()

  function assist(task: 'summarize' | 'draft') {
    setResult(undefined)
    void run(async () => {
      const response = await api<{ text: string }>('assistant', { ...selection, config, task })
      setResult({ text: response.text, isDraft: task === 'draft' })
    })
  }

  return (
    <div className="mail-dashboard">
      <header className="intro mailbox-intro">
        <div>
          <h1>Mail</h1>
          <p>{state.address}</p>
        </div>
        <div className="mail-actions">
          <Badge variant="outline" className="mail-badge" role="status">
            {state.mailOnline ? 'Mail online' : 'Starting mail services'}
          </Badge>
          {unlocked && <>
            <Button variant="ghost" size="icon" disabled={busy} onClick={lock} aria-label="Lock mailbox" title="Lock mailbox"><LockSimpleIcon /></Button>
            <Button disabled={busy} onClick={() => {
              setError('')
              setSendStatus(undefined)
              setCompose({ to: '', subject: '', text: '' })
            }}><PencilSimpleIcon /> Compose</Button>
          </>}
        </div>
      </header>

      {sendStatus && (
        <Alert role="status" variant={sendStatus.warning ? 'destructive' : 'default'}>
          <AlertDescription>{sendStatus.text}</AlertDescription>
        </Alert>
      )}
      <Tabs value={tab} onValueChange={value => changeTab(value as MailTab)}>
        <TabsList variant="line" className="dashboard-tabs" aria-label="Mail dashboard">
          <TabsTrigger value="inbox" disabled={busy}><TrayIcon /> Inbox</TabsTrigger>
          <TabsTrigger value="sent" disabled={busy}><PaperPlaneTiltIcon /> Sent</TabsTrigger>
          <TabsTrigger value="settings" disabled={busy}><GearSixIcon /> Settings</TabsTrigger>
        </TabsList>

        <TabsContent value="settings">
          <MailSettings state={state} config={config} onConfig={setConfig} />
        </TabsContent>

        <TabsContent value={folder}>
          {!unlocked ? (
            <Card className="mailbox-card mailbox-lock">
              <CardHeader>
                <h2>Unlock mailbox</h2>
              </CardHeader>
              <CardContent>
                <form className="unlock" onSubmit={event => {
                  event.preventDefault()
                  if (!busy) void run(() => loadFolder(folder))
                }}>
                  <Label className="field"><span>Mailbox password</span>
                    <Input type="password" autoComplete="current-password" value={password} onChange={event => setPassword(event.target.value)} required disabled={busy || !state.mailOnline} />
                  </Label>
                  <Button type="submit" disabled={busy || !state.mailOnline}>{busy ? 'Opening…' : `Open ${folderLabel}`}</Button>
                </form>
                {error && <Alert className="form-error" variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
              </CardContent>
            </Card>
          ) : (
            <Card className="mailbox-card mail-browser" aria-busy={busy}>
              <div className="mail-toolbar">
                <form className="mail-search" onSubmit={event => {
                  event.preventDefault()
                  if (!busy) void run(() => loadFolder(folder, searchDraft))
                }}>
                  <MagnifyingGlassIcon aria-hidden />
                  <Input name="query" type="search" placeholder={`Search ${folderLabel}`} aria-label={`Search ${folderLabel}`} value={searchDraft} onChange={event => setSearchDraft(event.target.value)} disabled={busy} maxLength={240} />
                  {searchDraft && <Button size="icon-xs" variant="ghost" type="button" aria-label="Clear search" disabled={busy} onClick={() => {
                    setSearchDraft('')
                    if (query) void run(() => loadFolder(folder))
                  }}><XIcon /></Button>}
                  <Button variant="outline" type="submit" disabled={busy}>Search</Button>
                </form>
                <Button size="icon" variant="outline" aria-label="Refresh folder" title="Refresh folder" disabled={busy} onClick={() => run(() => loadFolder(folder, query, page))}><ArrowClockwiseIcon /></Button>
              </div>
              {error && !compose && <Alert className="mail-browser-error" variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
              <div className="inbox-body">
                <section className="message-index" aria-label={`${folderLabel} messages`}>
                  {!messages ? (
                    <p className="empty-inbox" role="status">{busy ? 'Loading messages…' : 'Refresh to load messages.'}</p>
                  ) : messages.messages.length === 0 ? (
                    <p className="empty-inbox">{query ? 'No matching emails.' : page > 0 ? 'No emails on this page.' : folder === 'sent' ? 'No sent emails yet.' : 'Your inbox is empty.'}</p>
                  ) : (
                    <ul className="messages">
                      {messages.messages.map(item => (
                        <li key={item.uid}>
                          <button type="button" disabled={busy} aria-pressed={message?.uid === item.uid} onClick={() => run(async () => {
                            const data = await api<Message>('message', { ...selection, uid: item.uid })
                            setResult(undefined)
                            setMessage(data)
                            if (window.matchMedia('(max-width: 760px)').matches) {
                              requestAnimationFrame(() => reader.current?.focus())
                            }
                          })}>
                            <span className="message-list-text">
                              <span className="message-list-party">
                                {folder === 'inbox' && item.unread && <i aria-label="Unread" />}
                                {folder === 'sent' ? item.to || 'Unknown recipient' : item.from || 'Unknown sender'}
                              </span>
                              <strong>{item.subject || '(No subject)'}</strong>
                            </span>
                            <time dateTime={item.date}>{new Date(item.date).toLocaleDateString([], { month: 'short', day: 'numeric' })}</time>
                          </button>
                        </li>
                      ))}
                    </ul>
                  )}
                  {messages && (page > 0 || messages.hasOlder) && <div className="message-pagination">
                    <Button variant="ghost" size="sm" disabled={busy || page === 0} onClick={() => run(() => loadFolder(folder, query, page - 1))}><CaretLeftIcon /> Newer</Button>
                    <Button variant="ghost" size="sm" disabled={busy || !messages.hasOlder} onClick={() => run(() => loadFolder(folder, query, page + 1))}>Older <CaretRightIcon /></Button>
                  </div>}
                </section>
                {message ? <article className="opened-message" ref={reader} tabIndex={-1}>
                  <h2>{message.subject || '(No subject)'}</h2>
                  <div className="message-meta">
                    <p>{folder === 'sent' ? 'To ' + (message.to || 'Unknown recipient') : message.from}</p>
                    <time dateTime={message.date}>{readableDate(message.date)}</time>
                  </div>
                  <p className="message-body">{message.text || 'This message has no readable text. Open it in your email app for the full message.'}</p>
                  {message.truncated && <p className="muted">This preview covers part of the message. Open it in your email app to read the rest.</p>}
                  {message.text && <details className="message-tool">
                    <summary><SparkleIcon size={17} /> Mail assistant <CaretDownIcon size={15} /></summary>
                    <div className="assistant">
                      <p className="muted">These actions share the selected email with your configured model server.</p>
                      {modelReady ? <div className="mail-actions">
                        <Button variant="outline" disabled={busy} onClick={() => assist('summarize')}>Summarize email</Button>
                        {folder === 'inbox' && <Button variant="outline" disabled={busy} onClick={() => assist('draft')}>Draft a reply</Button>}
                      </div> : <Button variant="outline" disabled={busy} onClick={() => changeTab('settings')}>Configure the assistant</Button>}
                      {result && <p className="message-body assistant-result" role="status">{result.text}</p>}
                      {result?.isDraft && <Button variant="outline" disabled={busy || !!compose} onClick={() => {
                        const subject = message.subject.replace(/^re:\s*/i, '')
                        setError('')
                        setSendStatus(undefined)
                        setCompose({ to: message.from, subject: 'Re: ' + (subject || '(No subject)'), text: result.text })
                      }}>Use draft in compose</Button>}
                    </div>
                  </details>}
                  {messages && <Integrations key={`${folder}-${message.uid}`} selection={{ password, folder, uid: message.uid, validity: messages.validity }} busy={busy} run={run} />}
                </article> : <div className="reader-placeholder"><TrayIcon size={26} aria-hidden /><p>Select an email to read it.</p></div>}
              </div>
            </Card>
          )}
        </TabsContent>
      </Tabs>

      <Dialog open={!!compose} onOpenChange={open => {
        if (!open && !busy) {
          setCompose(undefined)
          setError('')
        }
      }}>
        {compose && <DialogContent className="compose-dialog" showCloseButton={!busy}>
          <DialogHeader>
            <DialogTitle>New message</DialogTitle>
            <DialogDescription>Send from {state.address}.</DialogDescription>
          </DialogHeader>
          <form className="compose-message" onSubmit={event => {
            event.preventDefault()
            if (busy) return
            setError('')
            void run(async () => {
              const response = await api<{ savedToSent: boolean }>('send', { password, ...compose })
              setCompose(undefined)
              setSendStatus({
                text: response.savedToSent ? 'Message queued for delivery and saved to Sent.' : 'Message queued for delivery. Layzure could not save a copy to Sent.',
                warning: !response.savedToSent,
              })
              if (tab === 'sent' && response.savedToSent) await loadFolder('sent')
            })
          }}>
            <fieldset disabled={busy}>
              <Label className="field"><span>To</span><Input value={compose.to} onChange={event => setCompose({ ...compose, to: event.target.value })} autoFocus required /></Label>
              <Label className="field"><span>Subject</span><Input value={compose.subject} onChange={event => setCompose({ ...compose, subject: event.target.value })} maxLength={240} required /></Label>
              <Label className="field"><span>Message</span><Textarea value={compose.text} onChange={event => setCompose({ ...compose, text: event.target.value })} rows={7} required /></Label>
            </fieldset>
            {error && <Alert variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
            <DialogFooter>
              <Button variant="ghost" type="button" disabled={busy} onClick={() => {
                setCompose(undefined)
                setError('')
              }}>Close</Button>
              <Button type="submit" disabled={busy}><PaperPlaneTiltIcon /> {busy ? 'Sending…' : 'Send email'}</Button>
            </DialogFooter>
          </form>
        </DialogContent>}
      </Dialog>
    </div>
  )
}
