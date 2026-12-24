import type {
  Access,
  AdminSeal,
  AdminUser,
  ApiToken,
  AuditEntry,
  Role,
  Seal,
  SealFacts,
  SealEvent,
  SealInfo,
  SealMeta,
  SealPatch,
  Settings,
  Status,
  TokenScope,
  User,
} from './api-types'

export interface ApiErrorFields {
  field?: string
  attemptsRemaining?: number
  lockedUntil?: string
  /** Seconds, from the Retry-After header. */
  retryAfter?: number
}

/** `code` is a server error code, or 'network' when no usable answer arrived. */
export class ApiError extends Error {
  constructor(
    readonly code: string,
    readonly status: number,
    readonly fields: ApiErrorFields = {},
  ) {
    super(code)
    this.name = 'ApiError'
  }
}

type SessionErrorHandler = (code: 'unauthorized' | 'password_change_required') => void
let onSessionError: SessionErrorHandler = () => {}

/** The session provider listens here, so every call reacts the same way when the session ends. */
export function setSessionErrorHandler(handler: SessionErrorHandler) {
  onSessionError = handler
}

function retryAfterSeconds(header: string | null): number | undefined {
  if (!header) return undefined
  const seconds = /^\d+$/.test(header) ? Number(header) : Math.ceil((Date.parse(header) - Date.now()) / 1000)
  return Number.isFinite(seconds) && seconds > 0 ? seconds : undefined
}

function toApiError(status: number, body: string, retryAfter: string | null): ApiError {
  let error: { code?: unknown } & ApiErrorFields = {}
  try {
    error = (JSON.parse(body) as { error?: typeof error }).error ?? {}
  } catch {
    // Not our JSON, for example an error page from a reverse proxy.
  }
  const fallback = status === 413 ? 'too_large' : status === 429 ? 'rate_limited' : 'internal'
  return new ApiError(typeof error.code === 'string' ? error.code : fallback, status, {
    field: error.field,
    attemptsRemaining: error.attemptsRemaining,
    lockedUntil: error.lockedUntil,
    retryAfter: retryAfterSeconds(retryAfter),
  })
}

function report(error: ApiError): ApiError {
  if (error.code === 'unauthorized' || error.code === 'password_change_required') onSessionError(error.code)
  return error
}

async function send(method: string, path: string, init: { json?: unknown; headers?: HeadersInit; quiet?: boolean } = {}) {
  const headers = new Headers(init.headers)
  if (init.json !== undefined) headers.set('Content-Type', 'application/json')
  let response: Response
  try {
    response = await fetch(path, {
      method,
      headers,
      body: init.json === undefined ? undefined : JSON.stringify(init.json),
      credentials: 'same-origin',
      cache: 'no-store',
    })
  } catch {
    throw new ApiError('network', 0)
  }
  if (!response.ok) {
    const body = await response.text().catch(() => '')
    const error = toApiError(response.status, body, response.headers.get('Retry-After'))
    throw init.quiet ? error : report(error)
  }
  return response
}

async function call<T>(method: string, path: string, json?: unknown, quiet?: boolean): Promise<T> {
  const response = await send(method, path, { json, quiet })
  if (response.status === 204) return undefined as T
  try {
    return (await response.json()) as T
  } catch {
    throw new ApiError('network', response.status)
  }
}

const id = encodeURIComponent
const query = (params: Record<string, string | undefined>) =>
  new URLSearchParams(Object.entries(params).filter((entry): entry is [string, string] => entry[1] !== undefined))

export interface AdminSealPage {
  seals: AdminSeal[]
  next: string | null
  usedBytes: number
  quotaBytes: number
}

export interface AuditPageData {
  entries: AuditEntry[]
  next: string | null
}

export type Progress = (fraction: number) => void

/** XMLHttpRequest because fetch cannot report upload progress. */
function createSeal(meta: SealMeta, blob: Blob, onProgress: Progress): Promise<{ seal: Seal }> {
  return new Promise((resolve, reject) => {
    const form = new FormData()
    form.append('meta', JSON.stringify(meta))
    form.append('blob', blob)
    const xhr = new XMLHttpRequest()
    xhr.open('POST', '/api/seals')
    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) onProgress(event.loaded / event.total)
    }
    xhr.onerror = () => reject(new ApiError('network', 0))
    xhr.onload = () => {
      if (xhr.status !== 201) {
        // Not reported to the session handler: the create page signs in again in place, so the content survives.
        reject(toApiError(xhr.status, xhr.responseText, xhr.getResponseHeader('Retry-After')))
        return
      }
      try {
        resolve(JSON.parse(xhr.responseText) as { seal: Seal })
      } catch {
        reject(new ApiError('network', xhr.status))
      }
    }
    xhr.send(form)
  })
}

async function downloadBlob(sealId: string, ticket: string, sizeBytes: number, onProgress: Progress) {
  const response = await send('GET', `/api/open/${id(sealId)}/blob`, { headers: { 'X-Seal-Ticket': ticket } })
  const total = Number(response.headers.get('Content-Length')) || sizeBytes
  const chunks: Uint8Array<ArrayBuffer>[] = []
  let received = 0
  try {
    const reader = response.body!.getReader()
    for (let part = await reader.read(); !part.done; part = await reader.read()) {
      chunks.push(part.value)
      received += part.value.length
      if (total) onProgress(Math.min(1, received / total))
    }
  } catch {
    throw new ApiError('network', response.status)
  }
  return new Blob(chunks).arrayBuffer()
}

export const api = {
  status: () => call<Status>('GET', '/api/status'),
  setup: (body: { token: string; username: string; password: string }) =>
    call<{ user: User }>('POST', '/api/setup', body),
  register: (body: { username: string; password: string }) => call<{ user: User }>('POST', '/api/register', body),
  login: (body: { username: string; password: string }) => call<{ user: User }>('POST', '/api/login', body),
  logout: () => call<void>('POST', '/api/logout'),
  /** `quiet` keeps an ended session from replacing the page. */
  changePassword: (body: { currentPassword: string; newPassword: string }, quiet?: boolean) =>
    call<{ user: User }>('POST', '/api/account/password', body, quiet),

  seals: () => call<{ seals: Seal[]; usedBytes: number; quotaBytes: number }>('GET', '/api/seals'),
  seal: (sealId: string) => call<{ seal: Seal; events: SealEvent[] }>('GET', `/api/seals/${id(sealId)}`),
  createSeal,
  updateSeal: (sealId: string, patch: SealPatch) => call<{ seal: Seal }>('PATCH', `/api/seals/${id(sealId)}`, patch),
  burnSeal: (sealId: string) => call<{ seal: Seal }>('POST', `/api/seals/${id(sealId)}/burn`),

  tokens: () => call<{ tokens: ApiToken[] }>('GET', '/api/tokens'),
  createToken: (body: { name: string; scopes: TokenScope[]; expiresInDays: number | null; currentPassword: string }) =>
    call<{ token: ApiToken; secret: string }>('POST', '/api/tokens', body),
  revokeToken: (tokenId: string) => call<void>('DELETE', `/api/tokens/${id(tokenId)}`),

  openInfo: (sealId: string, linkProof: string) =>
    call<SealInfo>('POST', `/api/open/${id(sealId)}/info`, { linkProof }),
  /** Repeating a request with the same ticket never uses a second view. */
  unlock: (sealId: string, body: { linkProof: string; openToken: string; ticket: string }) =>
    call<{ ticketExpiresAt: string }>('POST', `/api/open/${id(sealId)}/unlock`, body),
  downloadBlob,

  admin: {
    users: () => call<{ users: AdminUser[] }>('GET', '/api/admin/users'),
    createUser: (body: { username: string; role: Role }) =>
      call<{ user: AdminUser; temporaryPassword: string }>('POST', '/api/admin/users', body),
    rerollUser: (userId: string) =>
      call<{ user: AdminUser; temporaryPassword: string }>('POST', `/api/admin/users/${id(userId)}/reroll`),
    updateUser: (userId: string, patch: { role?: Role; disabled?: boolean }) =>
      call<{ user: AdminUser }>('PATCH', `/api/admin/users/${id(userId)}`, patch),
    deleteUser: (userId: string) => call<{ burnedSeals: number }>('DELETE', `/api/admin/users/${id(userId)}`),
    seals: (status: SealFacts['status'], before?: string) =>
      call<AdminSealPage>('GET', `/api/admin/seals?${query({ status, before })}`),
    setSealAccess: (sealId: string, access: Access) =>
      call<{ seal: AdminSeal }>('PATCH', `/api/admin/seals/${id(sealId)}`, { access }),
    burnSeal: (sealId: string) => call<{ seal: AdminSeal }>('POST', `/api/admin/seals/${id(sealId)}/burn`),
    settings: () => call<Settings>('GET', '/api/admin/settings'),
    updateSettings: (patch: Partial<Settings>) => call<Settings>('PATCH', '/api/admin/settings', patch),
    audit: (before?: string) => call<AuditPageData>('GET', `/api/admin/audit?${query({ before })}`),
  },
}
