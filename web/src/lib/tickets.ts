/**
 * A download ticket survives a reload of the same tab, so a dropped download does not cost another view.
 * The salt is kept with it because a seal on its last view no longer answers `info`. Neither is secret without
 * the link key and the password, which are never stored.
 */
export interface StoredTicket {
  ticket: string
  ticketExpiresAt: string
  salt: string
  sizeBytes: number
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
