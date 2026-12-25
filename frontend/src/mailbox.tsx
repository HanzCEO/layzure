import { useEffect, useRef, useState } from 'react'
import {
  ArrowClockwiseIcon, CaretLeftIcon, CaretRightIcon, GearSixIcon,
  LockSimpleIcon, MagnifyingGlassIcon, PaperPlaneTiltIcon, PencilSimpleIcon,
  PlugsIcon, SparkleIcon, TrayIcon, XIcon,
} from '@phosphor-icons/react'
import { api, ApiError, type Domains, type SetupState } from './api'
import { Integrations } from './integrations'
import { MailSettings } from './mail-settings'
import { DomainSettings } from './domains'
import { NativeSelect, NativeSelectOption } from '@/components/ui/native-select'
import { AgentActions, AgentConnection, type AgentSettings } from './agent'
import { Plugins } from './plugins'
import { useBrowserPlugins } from './plugin-browser'
import { Alert, AlertDescription } from '@/components/ui/alert'
import { Button } from '@/components/ui/button'
import { Card, CardContent, CardHeader } from '@/components/ui/card'
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs'
import { Textarea } from '@/components/ui/textarea'

export type MailFolder = 'inbox' | 'sent'
type MailTab = MailFolder | 'plugins' | 'agent' | 'settings'

interface Summary {
  uid: number
  subject: string
  from: string
  to: string
  date: string
  unread: boolean
}

export interface MessagePage {
  validity: number
  messages: Summary[]
  hasOlder: boolean
}

export interface Message extends Summary {
  text: string
  html?: string
  truncated: boolean
  htmlTruncated?: boolean
}

interface OutgoingMessage {
  to: string
  subject: string
  text: string
}

function readableDate(date: string) {
  return new Date(date).toLocaleString([], { dateStyle: 'medium', timeStyle: 'short' })
}

export function Mailbox({ state, domains, domainsError, reloadDomains, onAddDomain, onSelectMailbox, onSessionChange }: {
  state: SetupState
  domains?: Domains
  domainsError: string
  reloadDomains: () => void
  onAddDomain: () => void
  onSelectMailbox: (address: string) => void
  onSessionChange: () => void
}) {
  const [tab, setTab] = useState<MailTab>('inbox')
  const [folder, setFolder] = useState<MailFolder>('inbox')
  const [password, setPassword] = useState('')
  const [loginAddress, setLoginAddress] = useState('')
  const [account, setAccount] = useState(state.address)
  const mailPassword = state.webmail ? undefined : password
  const lastSignedIn = useRef(state.signedIn)
  const address = state.webmail ? account : state.address
  const localAddress = state.webmail ? undefined : address
  const [unlocked, setUnlocked] = useState(false)
  const [messages, setMessages] = useState<MessagePage>()
  const [message, setMessage] = useState<Message>()
  const [query, setQuery] = useState('')
  const [searchDraft, setSearchDraft] = useState('')
  const [page, setPage] = useState(0)
  const [agentSettings, setAgentSettings] = useState<AgentSettings>()
  const [compose, setCompose] = useState<OutgoingMessage>()
  const [sendStatus, setSendStatus] = useState<{ text: string, warning?: boolean }>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const reader = useRef<HTMLElement>(null)
  const dashboard = useRef<HTMLDivElement>(null)
  const pluginOutlet = useRef<HTMLDivElement>(null)
  useBrowserPlugins(!state.webmail || unlocked, dashboard, pluginOutlet, localAddress)

  async function run(action: () => Promise<void>) {
    setError('')
    setBusy(true)
    try { await action() }
    catch (problem) {
      if (state.webmail && unlocked && problem instanceof ApiError && problem.status === 401) clearMailbox()
      setError((problem as Error).message)
    }
    finally { setBusy(false) }
  }

  async function loadFolder(target: MailFolder, search = '', index = 0) {
    const data = await api<MessagePage>('inbox', { password: mailPassword, folder: target, query: search, page: index }, localAddress)
    setMessages(data)
    setMessage(undefined)
    setQuery(search)
    setSearchDraft(search)
    setPage(index)
    setUnlocked(true)
  }

  useEffect(() => {
    if (state.webmail && state.signedIn) void run(() => loadFolder('inbox'))
  }, [])

  useEffect(() => {
    if (state.webmail && lastSignedIn.current && !state.signedIn) clearMailbox()
    lastSignedIn.current = state.signedIn
  }, [state.signedIn])

  async function unlock(target: MailFolder) {
    if (state.webmail) {
      const session = await api<{ address: string }>('session/login', { address: loginAddress, password })
      setPassword('')
      setAccount(session.address)
      setUnlocked(true)
      onSessionChange()
    }
    await loadFolder(target)
  }

  function changeTab(next: MailTab) {
    if (busy || tab === next) return
    setTab(next)
    setError('')
    if ((next !== 'inbox' && next !== 'sent') || folder === next) return
    setFolder(next)
    setMessages(undefined)
    setMessage(undefined)
    setQuery('')
    setSearchDraft('')
    setPage(0)
    if (unlocked) void run(() => loadFolder(next))
  }

  function clearMailbox() {
    setUnlocked(false)
    setAccount(undefined)
    setLoginAddress('')
    setPassword('')
    setAgentSettings(undefined)
    setMessages(undefined)
    setMessage(undefined)
    setCompose(undefined)
    setSendStatus(undefined)
    setError('')
    setQuery('')
    setSearchDraft('')
    setPage(0)
  }

  async function lock() {
    if (state.webmail) {
      await api('session/logout', {})
      onSessionChange()
    }
    clearMailbox()
  }

  const folderLabel = folder === 'sent' ? 'Sent' : 'Inbox'
  const selection = { password: mailPassword, folder, uid: message?.uid, validity: messages?.validity }
  function openDraft(original: Message, text: string) {
    const subject = original.subject.replace(/^re:\s*/i, '')
    setError('')
    setSendStatus(undefined)
    setCompose({ to: original.from, subject: 'Re: ' + (subject || '(No subject)'), text })
  }

  function unlockPanel(target: MailFolder, text: string) {
    return (
      <Card className="mailbox-card mailbox-lock">
        <CardHeader><h2>{state.webmail ? 'Sign in to webmail' : 'Unlock mailbox'}</h2></CardHeader>
        <CardContent>
          <form className={state.webmail ? "unlock webmail-signin" : "unlock"} onSubmit={event => {
            event.preventDefault()
            if (!busy) void run(() => unlock(target))
          }}>
            {state.webmail && <Label className="field"><span>Email address</span>
              <Input type="email" autoComplete="username" value={loginAddress} onChange={event => setLoginAddress(event.target.value)} required disabled={busy} />
            </Label>}
            <Label className="field"><span>Mailbox password</span>
              <Input type="password" autoComplete="current-password" value={password} onChange={event => setPassword(event.target.value)} required disabled={busy || (!state.mailOnline && !state.webmail)} />
            </Label>
            <Button type="submit" disabled={busy || (!state.mailOnline && !state.webmail)}>{busy ? 'Opening…' : state.webmail ? 'Sign in' : text}</Button>
          </form>
          {!state.webmail && !state.mailOnline && <p className="muted" role="status">Starting mail services…</p>}
          {error && <Alert className="form-error" variant="destructive"><AlertDescription>{error}</AlertDescription></Alert>}
        </CardContent>
      </Card>
    )
  }

  return (
    <div className="mail-dashboard" ref={dashboard}>
      <header className="intro mailbox-intro">
        <div>
          <h1>Mail</h1>
          {!state.webmail && domains && domains.hosted.length > 1 ? (
            <NativeSelect aria-label="Choose mailbox" value={address} disabled={busy || !!compose}
              onChange={event => onSelectMailbox(event.target.value)}>
              {domains.hosted.map(domain => <NativeSelectOption key={domain.address} value={domain.address}>{domain.address}</NativeSelectOption>)}
            </NativeSelect>
          ) : address && <p>{address}</p>}
        </div>
        {unlocked && <div className="mail-actions">
            <Button variant="ghost" size="icon" disabled={busy} onClick={() => run(lock)} aria-label={state.webmail ? 'Sign out' : 'Lock mailbox'} title={state.webmail ? 'Sign out' : 'Lock mailbox'}><LockSimpleIcon /></Button>
            <Button disabled={busy} onClick={() => {
              setError('')
              setSendStatus(undefined)
              setCompose({ to: '', subject: '', text: '' })
            }}><PencilSimpleIcon /> Compose</Button>
        </div>}
      </header>

      <div className="plugin-outlet" ref={pluginOutlet} />

      {sendStatus && (
        <Alert role="status" variant={sendStatus.warning ? 'destructive' : 'default'}>
          <AlertDescription>{sendStatus.text}</AlertDescription>
        </Alert>
      )}
      <Tabs value={tab} onValueChange={value => changeTab(value as MailTab)}>
        <TabsList variant="line" className="dashboard-tabs" aria-label="Mail dashboard">
          <TabsTrigger value="inbox" disabled={busy}><TrayIcon /> Inbox</TabsTrigger>
          <TabsTrigger value="sent" disabled={busy}><PaperPlaneTiltIcon /> Sent</TabsTrigger>
          <TabsTrigger value="plugins" disabled={busy}><PlugsIcon /> Plugins</TabsTrigger>
          <TabsTrigger value="agent" disabled={busy}><SparkleIcon /> Agent</TabsTrigger>
          <TabsTrigger value="settings" disabled={busy}><GearSixIcon /> Settings</TabsTrigger>
        </TabsList>

        <TabsContent value="settings">
          {state.webmail && !unlocked ? unlockPanel(folder, 'Sign in to view settings') : (
            <MailSettings state={{ ...state, address }}>
              <DomainSettings domains={domains} error={domainsError} onRetry={reloadDomains}
                canManageDomains={!state.webmail || state.canManageDomains === true}
                adminDomains={state.adminDomains}
                onSetup={onAddDomain}
                onSelectMailbox={state.webmail ? undefined : selected => {
                  if (selected === address) changeTab('inbox')
                  else onSelectMailbox(selected)
                }} />
            </MailSettings>
          )}
        </TabsContent>

        <TabsContent value="plugins">
          {state.webmail && !unlocked ? unlockPanel(folder, 'Sign in for Plugins') : <Plugins admin={!state.webmail} />}
        </TabsContent>

        <TabsContent value="agent" className="max-w-xl" keepMounted>
          {unlocked ? (
            <AgentConnection settings={agentSettings} onSaved={setAgentSettings} />
          ) : tab === 'agent' ? unlockPanel(folder, 'Unlock for Agent') : null}
        </TabsContent>

        <TabsContent value={folder}>
          {!unlocked ? unlockPanel(folder, `Open ${folderLabel}`) : (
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
                            const validity = messages.validity
                            const data = await api<Message>('message', { ...selection, uid: item.uid, markRead: folder === 'inbox' }, localAddress)
                            setMessage(data)
                            setMessages(current => current?.validity === validity ? {
                              ...current,
                              messages: current.messages.map(summary => summary.uid === data.uid ? { ...summary, unread: data.unread } : summary),
                            } : current)
                            if (window.matchMedia('(max-width: 760px)').matches) {
                              requestAnimationFrame(() => reader.current?.focus())
                            }
                          })}>
                            <span className="message-list-text">
                              <span className="message-list-party">
                                {folder === 'sent' ? item.to || 'Unknown recipient' : item.from || 'Unknown sender'}
                              </span>
                              <span className="message-list-subject">{item.subject || '(No subject)'}</span>
                            </span>
                            <span className="message-list-meta">
                              <time dateTime={item.date}>{new Date(item.date).toLocaleDateString([], { month: 'short', day: 'numeric' })}</time>
                              {folder === 'inbox' && item.unread && <span className="message-list-unread">Unread</span>}
                            </span>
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
                  <EmailBody message={message} />
                  {message.text && messages && (agentSettings?.baseURL && agentSettings.model ? (
                    <AgentActions key={`${folder}-${messages.validity}-${message.uid}`} address={localAddress} password={mailPassword} busy={busy} selected={{ folder, validity: messages.validity, message }} onDraft={openDraft} />
                  ) : (
                    <div className="reader-actions">
                      <Button variant="outline" disabled={busy} onClick={() => changeTab('agent')}><SparkleIcon /> Configure Agent</Button>
                    </div>
                  ))}
                  {messages && <Integrations key={`${folder}-${message.uid}`} selection={{ password: mailPassword, folder, uid: message.uid, validity: messages.validity }} address={localAddress} busy={busy} run={run} />}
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
            <DialogDescription>Send from {address}.</DialogDescription>
          </DialogHeader>
          <form className="compose-message" onSubmit={event => {
            event.preventDefault()
            if (busy) return
            setError('')
            void run(async () => {
              const response = await api<{ savedToSent: boolean }>('send', { password: mailPassword, ...compose }, localAddress)
              setCompose(undefined)
              setSendStatus({
                text: response.savedToSent ? 'Message queued for delivery and saved to Sent.' : 'Message queued for delivery. Layzure could not save a copy to Sent.',
                warning: !response.savedToSent,
              })
              if (folder === 'sent' && response.savedToSent) await loadFolder('sent')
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

function EmailBody({ message }: { message: Message }) {
  return <>
    {message.html ? (
      // The mailbox API returns HTML rebuilt from an allowlist of formatting tags and link attributes.
      <div className="message-html" dangerouslySetInnerHTML={{ __html: message.html }} />
    ) : (
      <p className="message-body">{message.text || 'This message has no readable text. Open it in your email app for the full message.'}</p>
    )}
    {(message.html ? message.htmlTruncated : message.truncated) && <p className="muted">This preview covers part of the message. Open it in your email app to read the rest.</p>}
  </>
}
