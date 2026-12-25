export interface SetupState {
  step: number
  domain?: string
  mailbox?: string
  address?: string
  host?: string
  ip?: string
  mode?: "direct" | "relay"
  dkimRecord?: string
  testAddress?: string
  relayHost?: string
  relayPort?: string
  selector?: string
  probeSent: boolean
  probeSeen: boolean
  mailOnline: boolean
  certExpiry?: string
  webmail?: boolean
  signedIn?: boolean
  canManageDomains?: boolean
  managedWebmailAvailable?: boolean
  managedWebmail?: boolean
  webmailURL?: string
  adminDomains?: string[]
}

export interface HostedDomain {
  domain: string
  address: string
}

export interface Mailbox {
  domain: string
  address: string
}

export type DNSRecordStatus = 'verified' | 'missing' | 'mismatch' | 'duplicate' | 'unavailable' | 'selector-required'

export interface DomainDraft extends HostedDomain {
  phase: 'dns' | 'password' | 'test'
  dkimRecord?: string
  selector?: string
  testSubject?: string
  dns?: Record<'mx' | 'spf' | 'dkim' | 'dmarc', DNSRecordStatus>
}

export interface Domains {
  hosted: HostedDomain[]
  mailboxes?: Mailbox[]
  draft?: DomainDraft
}

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export async function api<T>(path: string, body?: object, address?: string): Promise<T> {
  const headers = new Headers()
  if (body !== undefined) headers.set('Content-Type', 'application/json')
  if (address) headers.set('X-Layzure-Mailbox', address)
  const response = await fetch('/api/' + path, {
    method: body === undefined ? 'GET' : 'POST',
    headers,
    body: JSON.stringify(body),
  })
  if (!response.ok) {
    const data = await response.json().catch(() => ({}))
    throw new ApiError(data.error ?? 'Layzure could not complete that request.', response.status)
  }
  return response.json()
}
