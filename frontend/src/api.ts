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
  managedWebmailAvailable?: boolean
  managedWebmail?: boolean
  webmailURL?: string
}

export class ApiError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.status = status
  }
}

export async function api<T>(path: string, body?: object): Promise<T> {
  const response = await fetch('/api/' + path, body === undefined ? undefined : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  })
  if (!response.ok) {
    const data = await response.json().catch(() => ({}))
    throw new ApiError(data.error ?? 'Layzure could not complete that request.', response.status)
  }
  return response.json()
}
