/** Shapes from docs/API.md. */
export type Role = 'admin' | 'user'
export type Access = 'public' | 'login'

export interface User {
  id: string
  username: string
  role: Role
  mustChangePassword: boolean
}

export interface Limits {
  maxSealBytes: number
  userQuotaBytes: number
  maxFiles: number
  maxExpirySeconds: number
  defaultExpirySeconds: number
  maxViews: number
}

export interface Status {
  setupRequired: boolean
  registrationOpen: boolean
  version: string
  user: User | null
  limits: Limits
}

export type BurnReason = 'expired' | 'views' | 'owner' | 'admin'

export interface SealFacts {
  id: string
  access: Access
  status: 'active' | 'burned'
  createdAt: string
  expiresAt: string
  sizeBytes: number
  viewCount: number
  maxViews: number | null
  burnedAt: string | null
  burnReason: BurnReason | null
}

export interface Seal extends SealFacts {
  label: string
}

export interface AdminSeal extends SealFacts {
  owner: string
}

export type SealEventType =
  | 'created'
  | 'opened'
  | 'updated'
  | 'locked'
  | 'burned'
  | 'admin_access_changed'
  | 'admin_burned'

export interface SealEvent {
  at: string
  type: SealEventType
  detail: string
}

export interface SealMeta {
  cryptoVersion: 1
  label: string
  access: Access
  maxViews: number | null
  expiresInSeconds: number
  salt: string
  linkProofHash: string
  openTokenHash: string
}

export type SealPatch = Partial<Pick<Seal, 'label' | 'access' | 'maxViews' | 'expiresAt'>>

export interface SealInfo {
  access: Access
  loginRequired: boolean
  cryptoVersion: number
  salt: string
  sizeBytes: number
  expiresAt: string
  viewsRemaining: number | null
  lockedUntil: string | null
}

export interface Ticket {
  ticket: string
  ticketExpiresAt: string
}

export interface AdminUser extends User {
  disabled: boolean
  createdAt: string
  lastLoginAt: string | null
  temporaryPasswordExpiresAt: string | null
  activeSeals: number
  usedBytes: number
}

export interface Settings {
  registrationOpen: boolean
  maxSealBytes: number
  userQuotaBytes: number
  serverQuotaBytes: number
}

export type TokenScope = 'seals:read' | 'seals:write' | 'seals:open'

export interface ApiToken {
  id: string
  name: string
  /** May hold scopes a newer server knows and this page does not. */
  scopes: string[]
  createdAt: string
  expiresAt: string | null
  lastUsedAt: string | null
}

export interface AuditEntry {
  id: string | number
  at: string
  actor: string
  action: string
  target: string
  detail: string
}
