import { toBase64Url } from './crypto/encoding'

const TICKET_BYTES = 32
/** How long the server honours a ticket. Used until it answers with the exact time. */
const TICKET_LIFETIME_MS = 15 * 60_000

/**
 * A ticket is chosen here and stored before it is sent, so neither a lost answer nor a reload of the tab costs
 * another view. The salt is kept with it because a seal on its last view no longer answers `info`. None of this
 * is secret without the link key and the password, which are never stored.
 */
export interface StoredTicket {
  ticket: string
  ticketExpiresAt: string
  /** False while the server has not confirmed that this ticket opened the seal. */
  confirmed: boolean
  lastView: boolean
  salt: string
  sizeBytes: number
}

export function newTicket(facts: Pick<StoredTicket, 'lastView' | 'salt' | 'sizeBytes'>): StoredTicket {
  return {
    ...facts,
    ticket: toBase64Url(crypto.getRandomValues(new Uint8Array(TICKET_BYTES))),
    ticketExpiresAt: new Date(Date.now() + TICKET_LIFETIME_MS).toISOString(),
    confirmed: false,
  }
}

const key = (sealId: string) => `cinderseal.ticket.${sealId}`

export function storeTicket(sealId: string, ticket: StoredTicket) {
  try {
    sessionStorage.setItem(key(sealId), JSON.stringify(ticket))
  } catch {
    // Storage is blocked: a retry still works until the page is closed.
  }
}

export function clearTicket(sealId: string) {
  try {
    sessionStorage.removeItem(key(sealId))
  } catch {
    // Nothing was stored.
  }
}

export function readTicket(sealId: string): StoredTicket | null {
  try {
    const ticket = JSON.parse(sessionStorage.getItem(key(sealId)) ?? 'null') as StoredTicket | null
    if (ticket && Date.parse(ticket.ticketExpiresAt) > Date.now()) return ticket
  } catch {
    // Blocked or damaged storage counts as no ticket.
  }
  clearTicket(sealId)
  return null
}
