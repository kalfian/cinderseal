import { createHash, randomBytes } from 'node:crypto'
import type { AdminUser, ApiToken, AuditEntry, Seal, SealEvent, SealMeta, Settings, User } from '../src/lib/api-types.ts'

interface MockUser extends Omit<AdminUser, 'activeSeals' | 'usedBytes'> {
  password: string
}
interface MockSeal extends Seal {
  owner: string
  events: SealEvent[]
  secret?: { salt: string; linkProofHash: string; openTokenHash: string; blob: ArrayBuffer }
  failures: number
  lockedUntil: string | null
}

const DAY = 86_400_000
const iso = (ms: number) => new Date(ms).toISOString()
const token = (bytes = 16) => randomBytes(bytes).toString('base64url')
const sha = (value: string) => createHash('sha256').update(Buffer.from(value, 'base64url')).digest('base64url')

class Failure extends Error {
  constructor(
    readonly status: number,
    readonly code: string,
    readonly extra: object = {},
  ) {
    super(code)
  }
}

/** A development stand-in for the Go server, with sample accounts "admin" and "sari" (password "password"). */
export function createMockApi({ empty }: { empty: boolean }) {
  const users: MockUser[] = []
  const seals: MockSeal[] = []
  const audit: AuditEntry[] = []
  const apiTokens: (ApiToken & { owner: string })[] = []
  const sessions = new Map<string, string>()
  const tickets = new Map<string, { seal: string; openToken: string; expires: number }>()
  const settings: Settings = {
    registrationOpen: true,
    maxSealBytes: 20 * 1024 ** 2,
    userQuotaBytes: 500 * 1024 ** 2,
    serverQuotaBytes: 10 * 1024 ** 3,
  }

  const log = (actor: string, action: string, target: string, detail = '') =>
    audit.unshift({ id: audit.length + 1, at: iso(Date.now()), actor, action, target, detail })

  function addUser(username: string, password: string, role: User['role'], temporary = false): MockUser {
    const user: MockUser = {
      id: token(),
      username,
      password,
      role,
      mustChangePassword: temporary,
      disabled: false,
      createdAt: iso(Date.now()),
      lastLoginAt: null,
      temporaryPasswordExpiresAt: temporary ? iso(Date.now() + 3 * DAY) : null,
    }
    users.push(user)
    return user
  }

  function addSeal(owner: string, facts: Partial<MockSeal>): MockSeal {
    const createdAt = facts.createdAt ?? iso(Date.now())
    const seal: MockSeal = {
      id: token(),
      label: '',
      access: 'login',
      status: 'active',
      createdAt,
      expiresAt: iso(Date.now() + DAY),
      sizeBytes: 2048,
      viewCount: 0,
      maxViews: null,
      burnedAt: null,
      burnReason: null,
      owner,
      events: [{ at: createdAt, type: 'created', detail: '' }],
      failures: 0,
      lockedUntil: null,
      ...facts,
    }
    seals.unshift(seal)
    return seal
  }

  if (!empty) seed()

  function seed() {
    addUser('admin', 'password', 'admin')
    addUser('sari', 'password', 'user')
    addUser('budi.pratama', 'password', 'user', true)
    const now = Date.now()
    // Enough for a second page in the admin lists.
    for (let day = 130; day > 10; day--) {
      const at = iso(now - (day / 5) * DAY)
      addSeal('sari', { createdAt: at, expiresAt: at, status: 'burned', burnedAt: at, burnReason: 'expired' })
      log('admin', 'settings_changed', '', `userQuotaBytes: ${day} MiB`)
    }
    addSeal('admin', {
      label: 'Old VPN profile',
      createdAt: iso(now - 9 * DAY),
      expiresAt: iso(now - 2 * DAY),
      status: 'burned',
      burnedAt: iso(now - 2 * DAY),
      burnReason: 'expired',
      viewCount: 4,
    })
    addSeal('admin', {
      label: 'Router admin password',
      createdAt: iso(now - 3 * DAY),
      expiresAt: iso(now + 4 * DAY),
      status: 'burned',
      burnedAt: iso(now - DAY),
      burnReason: 'views',
      viewCount: 1,
      maxViews: 1,
    })
    addSeal('sari', { label: 'Private', createdAt: iso(now - DAY), expiresAt: iso(now + 6 * DAY), access: 'public' })
    addSeal('admin', {
      label: 'Staging database backup',
      createdAt: iso(now - 0.7 * DAY),
      expiresAt: iso(now + 0.3 * DAY),
      sizeBytes: 14_200_000,
      viewCount: 2,
      maxViews: 5,
    })
    addSeal('admin', {
      label: 'Contract scans for the notary',
      createdAt: iso(now - 0.1 * DAY),
      expiresAt: iso(now + 6.9 * DAY),
      sizeBytes: 3_400_000,
      access: 'public',
    })
    log('admin', 'user_created', 'sari', 'user')
    log('admin', 'settings_changed', '', 'registrationOpen: true')
    log('(cli)', 'backup_restored', '', 'users: 3')
    log('admin', 'seal_burned', seals[0]!.id, 'owner: admin')
    log('sari', 'something_new', 'sari')
    apiTokens.push({
      id: token(),
      owner: 'admin',
      name: 'Laptop agent',
      scopes: ['seals:read', 'seals:write'],
      createdAt: iso(now - 20 * DAY),
      expiresAt: iso(now + 70 * DAY),
      lastUsedAt: iso(now - DAY),
    })
  }

  const publicUser = ({ id, username, role, mustChangePassword }: MockUser): User => ({
    id,
    username,
    role,
    mustChangePassword,
  })
  const publicSeal = (seal: MockSeal) => omit(seal, 'events', 'secret', 'failures', 'lockedUntil', 'owner')
  const adminSeal = (seal: MockSeal) => omit(seal, 'events', 'secret', 'failures', 'lockedUntil', 'label')
  const adminUser = (user: MockUser): AdminUser => ({
    ...omit(user, 'password'),
    activeSeals: seals.filter((seal) => seal.owner === user.username && seal.status === 'active').length,
    usedBytes: used(user.username),
  })
  const used = (owner?: string) =>
    seals
      .filter((seal) => seal.status === 'active' && (!owner || seal.owner === owner))
      .reduce((sum, seal) => sum + seal.sizeBytes, 0)

  function burn(seal: MockSeal, reason: NonNullable<Seal['burnReason']>) {
    if (seal.status === 'burned') return
    Object.assign(seal, { status: 'burned', burnedAt: iso(Date.now()), burnReason: reason })
    seal.events.unshift({ at: iso(Date.now()), type: reason === 'admin' ? 'admin_burned' : 'burned', detail: reason })
    if (reason !== 'views') delete seal.secret
  }

  function find<T>(items: T[], match: (item: T) => boolean): T {
    const item = items.find(match)
    if (!item) throw new Failure(404, 'not_found')
    return item
  }

  async function route(request: Request): Promise<Response> {
    const { pathname, searchParams } = new URL(request.url)
    const cookie = /mock_session=([\w-]+)/.exec(request.headers.get('cookie') ?? '')?.[1] ?? ''
    const user = users.find((candidate) => candidate.id === sessions.get(cookie) && !candidate.disabled)
    const [, , area, id = '', verb = ''] = pathname.split('/')
    const key = `${request.method} /${area}`
    const isJson = request.headers.get('content-type')?.includes('json')
    // eslint-disable-next-line @typescript-eslint/no-explicit-any
    const body: any = isJson ? await request.json() : {}

    function signIn(account: MockUser, status = 200) {
      const session = token(32)
      sessions.set(session, account.id)
      account.lastLoginAt = iso(Date.now())
      return json({ user: publicUser(account) }, status, {
        'set-cookie': `mock_session=${session}; HttpOnly; SameSite=Strict; Path=/`,
      })
    }

    switch (key) {
      case 'GET /status':
        return json({
          setupRequired: users.length === 0,
          registrationOpen: settings.registrationOpen,
          version: 'mock',
          // A local address, so links use the address the page is open on.
          baseUrl: 'http://localhost',
          user: user ? publicUser(user) : null,
          limits: {
            maxSealBytes: settings.maxSealBytes,
            userQuotaBytes: settings.userQuotaBytes,
            maxFiles: 10,
            maxExpirySeconds: 2592000,
            defaultExpirySeconds: 86400,
            maxViews: 100,
          },
        })
      case 'POST /setup':
        if (users.length > 0) throw new Failure(409, 'setup_done')
        if (body.token !== 'mock-token') throw new Failure(403, 'invalid_setup_token')
        return signIn(addUser(body.username, body.password, 'admin'), 201)
      case 'POST /register':
        if (!settings.registrationOpen) throw new Failure(403, 'registration_closed')
        if (users.some((u) => u.username === body.username)) throw new Failure(409, 'username_taken')
        return signIn(addUser(body.username, body.password, 'user'), 201)
      case 'POST /login': {
        const account = users.find((u) => u.username === body.username && u.password === body.password && !u.disabled)
        if (!account) throw new Failure(401, 'invalid_credentials')
        return signIn(account)
      }
      case 'POST /logout':
        sessions.delete(cookie)
        return new Response(null, { status: 204 })
      case 'POST /open':
      case 'GET /open':
        return open(request, id, verb, body, user)
    }

    if (!user) throw new Failure(401, 'unauthorized')
    if (key === 'POST /account') {
      if (body.currentPassword !== user.password) throw new Failure(403, 'wrong_password')
      Object.assign(user, { password: body.newPassword, mustChangePassword: false, temporaryPasswordExpiresAt: null })
      return json({ user: publicUser(user) })
    }
    if (user.mustChangePassword) throw new Failure(403, 'password_change_required')

    if (area === 'admin') {
      if (user.role !== 'admin') throw new Failure(403, 'forbidden')
      return admin(request.method, id, verb, pathname.split('/')[5], body, user, searchParams)
    }
    if (area === 'tokens') return tokens(request.method, id, body, user)
    if (area !== 'seals') throw new Failure(404, 'not_found')
    if (!id && request.method === 'GET') {
      const own = seals.filter((seal) => seal.owner === user.username)
      return json({ seals: own.map(publicSeal), usedBytes: used(user.username), quotaBytes: settings.userQuotaBytes })
    }
    if (!id) {
      const form = await request.formData()
      const meta = JSON.parse(String(form.get('meta'))) as SealMeta
      const blob = await (form.get('blob') as File).arrayBuffer()
      const seal = addSeal(user.username, {
        label: meta.label,
        access: meta.access,
        maxViews: meta.maxViews,
        expiresAt: iso(Date.now() + meta.expiresInSeconds * 1000),
        sizeBytes: blob.byteLength,
        secret: { salt: meta.salt, linkProofHash: meta.linkProofHash, openTokenHash: meta.openTokenHash, blob },
      })
      return json({ seal: publicSeal(seal) }, 201)
    }
    const seal = find(seals, (s) => s.id === id && s.owner === user.username)
    if (verb === 'burn') burn(seal, 'owner')
    else if (request.method === 'PATCH') {
      if (seal.status === 'burned') throw new Failure(409, 'seal_burned')
      Object.assign(seal, body)
      seal.events.unshift({ at: iso(Date.now()), type: 'updated', detail: '' })
    } else return json({ seal: publicSeal(seal), events: seal.events })
    return json({ seal: publicSeal(seal) })
  }

  function open(
    request: Request,
    id: string,
    verb: string,
    body: { linkProof: string; openToken: string; ticket: string },
    user?: MockUser,
  ) {
    const seal = seals.find((s) => s.id === id)
    if (!seal?.secret) throw new Failure(404, 'seal_unavailable')
    const loginRequired = seal.access === 'login' && (!user || user.mustChangePassword)
    if (verb === 'blob') {
      const ticket = tickets.get(request.headers.get('x-seal-ticket') ?? '')
      if (ticket?.seal !== id || ticket.expires < Date.now()) throw new Failure(404, 'seal_unavailable')
      if (loginRequired) throw new Failure(401, 'login_required')
      return new Response(seal.secret.blob, { headers: { 'content-type': 'application/octet-stream' } })
    }
    const issued = tickets.get(body.ticket)
    if (verb === 'unlock' && issued?.seal === id && issued.openToken === body.openToken && issued.expires > Date.now()) {
      return json({ ticketExpiresAt: iso(issued.expires) })
    }
    if (seal.status === 'burned' || sha(body.linkProof) !== seal.secret.linkProofHash) {
      throw new Failure(404, 'seal_unavailable')
    }
    if (seal.lockedUntil && Date.parse(seal.lockedUntil) < Date.now()) seal.lockedUntil = null
    if (verb === 'info') {
      return json({
        access: seal.access,
        loginRequired,
        cryptoVersion: 1,
        salt: seal.secret.salt,
        sizeBytes: seal.sizeBytes,
        expiresAt: seal.expiresAt,
        viewsRemaining: seal.maxViews === null ? null : seal.maxViews - seal.viewCount,
        lockedUntil: seal.lockedUntil,
      })
    }
    if (loginRequired) throw new Failure(401, 'login_required')
    if (seal.lockedUntil) throw new Failure(423, 'seal_locked', { lockedUntil: seal.lockedUntil })
    if (sha(body.openToken) !== seal.secret.openTokenHash) {
      seal.failures++
      const attemptsRemaining = 10 - seal.failures
      if (attemptsRemaining === 0) {
        seal.failures = 0
        seal.lockedUntil = iso(Date.now() + 15 * 60_000)
        seal.events.unshift({ at: iso(Date.now()), type: 'locked', detail: '' })
      }
      throw new Failure(403, 'wrong_password', { attemptsRemaining })
    }
    seal.failures = 0
    seal.viewCount++
    seal.events.unshift({ at: iso(Date.now()), type: 'opened', detail: '' })
    if (seal.viewCount === seal.maxViews) burn(seal, 'views')
    const expires = Math.min(Date.now() + 15 * 60_000, Date.parse(seal.expiresAt))
    tickets.set(body.ticket, { seal: id, openToken: body.openToken, expires })
    return json({ ticketExpiresAt: iso(expires) })
  }

  function tokens(
    method: string,
    id: string,
    body: { name: string; scopes: string[]; expiresInDays: number | null },
    user: MockUser,
  ) {
    const own = apiTokens.filter((item) => item.owner === user.username)
    if (method === 'GET') return json({ tokens: own.map((item) => omit(item, 'owner')) })
    if (method === 'DELETE') {
      const revoked = find(own, (item) => item.id === id)
      apiTokens.splice(apiTokens.indexOf(revoked), 1)
      log(user.username, 'token_revoked', user.username, revoked.name)
      return new Response(null, { status: 204 })
    }
    if (own.length >= 20) throw new Failure(409, 'token_limit')
    const created = {
      id: token(),
      owner: user.username,
      name: body.name,
      scopes: body.scopes,
      createdAt: iso(Date.now()),
      expiresAt: body.expiresInDays === null ? null : iso(Date.now() + body.expiresInDays * DAY),
      lastUsedAt: null,
    }
    apiTokens.unshift(created)
    log(user.username, 'token_created', user.username, created.name)
    return json({ token: omit(created, 'owner'), secret: `cs_${token(32)}` }, 201)
  }

  function admin(
    method: string,
    area: string,
    id: string,
    verb: string | undefined,
    body: { username?: string; role?: User['role']; disabled?: boolean },
    actor: MockUser,
    params: URLSearchParams,
  ) {
    if (area === 'audit') {
      const { items, next } = page(audit, params)
      return json({ entries: items, next })
    }
    if (area === 'settings') return json(method === 'PATCH' ? Object.assign(settings, body) : settings)
    if (area === 'seals') {
      if (!id) {
        const { items, next } = page(
          seals.filter((seal) => seal.status === (params.get('status') ?? 'active')),
          params,
        )
        return json({ seals: items.map(adminSeal), next, usedBytes: used(), quotaBytes: settings.serverQuotaBytes })
      }
      const seal = find(seals, (s) => s.id === id)
      if (verb === 'burn') burn(seal, 'admin')
      else {
        Object.assign(seal, body)
        seal.events.unshift({ at: iso(Date.now()), type: 'admin_access_changed', detail: seal.access })
      }
      return json({ seal: adminSeal(seal) })
    }
    if (!id && method === 'GET') return json({ users: users.map(adminUser) })
    const temporaryPassword = token(12)
    if (!id) {
      if (users.some((u) => u.username === body.username)) throw new Failure(409, 'username_taken')
      const created = addUser(body.username!, temporaryPassword, body.role!, true)
      log(actor.username, 'user_created', created.username, created.role)
      return json({ user: adminUser(created), temporaryPassword }, 201)
    }
    const user = find(users, (u) => u.id === id)
    if (verb === 'reroll') {
      Object.assign(user, {
        password: temporaryPassword,
        mustChangePassword: true,
        temporaryPasswordExpiresAt: iso(Date.now() + 3 * DAY),
      })
      return json({ user: adminUser(user), temporaryPassword })
    }
    if (user === actor && (method === 'DELETE' || 'disabled' in body)) throw new Failure(409, 'cannot_modify_self')
    const loses = method === 'DELETE' || body.disabled || body.role === 'user'
    const admins = users.filter((u) => u.role === 'admin' && !u.disabled)
    if (loses && admins.length === 1 && admins[0] === user) throw new Failure(409, 'last_admin')
    if (method === 'PATCH') return json({ user: adminUser(Object.assign(user, body)) })
    const own = seals.filter((seal) => seal.owner === user.username)
    const burnedSeals = own.filter((seal) => seal.status === 'active').length
    for (const seal of own) seals.splice(seals.indexOf(seal), 1)
    users.splice(users.indexOf(user), 1)
    return json({ burnedSeals })
  }

  return async (request: Request): Promise<Response> => {
    try {
      return await route(request)
    } catch (error) {
      if (error instanceof Failure) {
        return json({ error: { code: error.code, message: error.code, ...error.extra } }, error.status)
      }
      console.error(error)
      return json({ error: { code: 'internal', message: 'mock failure' } }, 500)
    }
  }
}

const PAGE_SIZE = 100

function page<T extends { id: string | number }>(all: T[], params: URLSearchParams) {
  const before = params.get('before')
  const start = before ? all.findIndex((item) => String(item.id) === before) + 1 : 0
  const items = all.slice(start, start + PAGE_SIZE)
  return { items, next: start + PAGE_SIZE < all.length ? String(items.at(-1)!.id) : null }
}

function omit<T extends object, K extends keyof T>(value: T, ...keys: K[]): Omit<T, K> {
  return Object.fromEntries(Object.entries(value).filter(([key]) => !keys.includes(key as K))) as Omit<T, K>
}

function json(value: unknown, status = 200, headers: Record<string, string> = {}) {
  return new Response(JSON.stringify(value), {
    status,
    headers: { 'content-type': 'application/json', 'cache-control': 'no-store', ...headers },
  })
}
