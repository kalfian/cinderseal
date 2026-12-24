import { useCallback, useEffect, useReducer, useRef } from 'react'
import { api, ApiError } from '../../lib/api'
import type { SealInfo } from '../../lib/api-types'
import { decryptSeal, deriveKeys, deriveLinkProof, isValidLinkKey, SealCryptoError } from '../../lib/crypto'
import { hasCode, needsLogin } from '../../lib/errors'
import { clearTicket, newTicket, readTicket, storeTicket, type StoredTicket } from '../../lib/tickets'
import { wait } from '../../lib/wait'
import { openReducer, type Grant, type OpenEvent, type Refusal } from './machine'

/** Pauses before an unanswered unlock is sent again. */
const RETRY_DELAYS_MS = [1000, 3000, 6000]

/** No answer, or one from a proxy or a failing server: the seal may or may not have opened. */
const isLost = (error: unknown) => error instanceof ApiError && (error.code === 'network' || error.status >= 500)

/** Answers that a valid ticket never gets, so no earlier request with it opened the seal either. */
const isRefusal = (error: unknown) =>
  ['wrong_password', 'seal_locked', 'seal_unavailable'].some((code) => hasCode(error, code))

/** Drives one seal link. The link key and password stay in this closure: never stored, logged or sent. */
export function useOpenSeal(sealId: string, linkKey: string) {
  const [state, dispatch] = useReducer(openReducer, { step: 'loading' })
  const mounted = useRef(false)
  const send = useCallback((event: OpenEvent) => {
    if (mounted.current) dispatch(event)
  }, [])

  const loadInfo = useCallback(
    async (refusal?: Refusal) => {
      try {
        const info = await api.openInfo(sealId, await deriveLinkProof(linkKey))
        send({ type: 'info', info, now: Date.now(), refusal })
      } catch (error) {
        if (hasCode(error, 'seal_unavailable')) send({ type: 'unavailable' })
        else send({ type: 'load_failed', error })
      }
    },
    [sealId, linkKey, send],
  )

  const load = useCallback(() => {
    if (!isValidLinkKey(linkKey)) {
      send({ type: 'bad_link' })
      return
    }
    const ticket = readTicket(sealId)
    if (ticket) {
      send({ type: 'ticket_found', ticket })
      return
    }
    send({ type: 'load' })
    void loadInfo()
  }, [sealId, linkKey, loadInfo, send])

  useEffect(() => {
    mounted.current = true
    load()
    return () => {
      mounted.current = false
    }
  }, [load])

  const download = useCallback(
    async (grant: Grant): Promise<'done' | 'no_ticket'> => {
      const { ticket, encKey, verified } = grant
      send({ type: 'phase', phase: 'download' })
      let blob: ArrayBuffer
      try {
        blob = await api.downloadBlob(sealId, ticket.ticket, ticket.sizeBytes, (progress) =>
          send({ type: 'progress', progress }),
        )
      } catch (error) {
        // The answer for a ticket that never opened the seal or expired, and for a seal burned in the meantime.
        if (hasCode(error, 'seal_unavailable')) return 'no_ticket'
        send({ type: 'interrupted', grant, error })
        return 'done'
      }
      const accepted = { ...ticket, confirmed: true }
      storeTicket(sealId, accepted)
      send({ type: 'phase', phase: 'decrypt' })
      try {
        const content = await decryptSeal(blob, encKey, ticket.salt)
        // The ticket was for lost answers. Kept after the last view, it would let the next person at this browser in.
        if (ticket.lastView) clearTicket(sealId)
        send({ type: 'opened', content, lastView: ticket.lastView })
      } catch (error) {
        if (!(error instanceof SealCryptoError)) {
          send({ type: 'interrupted', grant: { ...grant, ticket: accepted }, error })
        } else if (error.code === 'decrypt_failed' && !verified) {
          send({ type: 'resume_failed', ticket: accepted, wrong: true })
        } else {
          send({ type: 'damaged' })
        }
      }
      return 'done'
    },
    [sealId, send],
  )

  const giveUpTicket = useCallback(
    async (refusal?: Refusal) => {
      clearTicket(sealId)
      await loadInfo(refusal)
    },
    [sealId, loadInfo],
  )

  /** Sends the unlock, and sends the same one again when no answer comes. Then downloads. */
  const claim = useCallback(
    async (grant: Grant) => {
      let ticketExpiresAt: string
      for (let attempt = 0; ; attempt++) {
        try {
          const linkProof = await deriveLinkProof(linkKey)
          const { ticket } = grant.ticket
          ticketExpiresAt = (await api.unlock(sealId, { linkProof, openToken: grant.openToken, ticket })).ticketExpiresAt
          break
        } catch (error) {
          if (isLost(error) && attempt < RETRY_DELAYS_MS.length) {
            send({ type: 'phase', phase: 'retry' })
            await wait(RETRY_DELAYS_MS[attempt]!)
            if (!mounted.current) return
            continue
          }
          // An earlier request may have opened the seal, so only a clear refusal ends the ticket.
          if (isLost(error) || (attempt > 0 && !isRefusal(error))) {
            send({ type: 'interrupted', grant, error })
            return
          }
          const left = hasCode(error, 'wrong_password') ? error.fields.attemptsRemaining : undefined
          if (left) await giveUpTicket({ kind: 'wrong_password', attemptsRemaining: left })
          // The refreshed facts show a lock, a login or a burned seal better than the error does.
          else await giveUpTicket(isRefusal(error) || needsLogin(error) ? undefined : { kind: 'error', error })
          return
        }
      }
      const ticket = { ...grant.ticket, ticketExpiresAt, confirmed: true }
      storeTicket(sealId, ticket)
      const result = await download({ ...grant, ticket, verified: true })
      if (result === 'no_ticket') await giveUpTicket({ kind: 'ticket_expired' })
    },
    [sealId, linkKey, send, download, giveUpTicket],
  )

  /**
   * Goes on with a ticket from before. Downloading first shows whether an unconfirmed ticket had opened the seal,
   * without spending a view or a password attempt.
   */
  const resumeGrant = useCallback(
    async (grant: Grant) => {
      if ((await download(grant)) === 'done') return
      if (grant.ticket.confirmed) await giveUpTicket({ kind: 'ticket_expired' })
      else await claim(grant)
    },
    [download, claim, giveUpTicket],
  )

  /** Uses one view when the password is right. */
  const unlock = useCallback(
    async (info: SealInfo, password: string) => {
      send({ type: 'phase', phase: 'keys' })
      let grant: Grant
      try {
        const { openToken, encKey } = await deriveKeys(linkKey, password, info.salt)
        const ticket = newTicket({ lastView: info.viewsRemaining === 1, salt: info.salt, sizeBytes: info.sizeBytes })
        grant = { ticket, openToken, encKey, verified: false }
      } catch (error) {
        send({ type: 'info', info, now: Date.now(), refusal: { kind: 'error', error } })
        return
      }
      storeTicket(sealId, grant.ticket)
      await claim(grant)
    },
    [sealId, linkKey, send, claim],
  )

  /** After a reload: the ticket is still there, only the key has to be derived again. */
  const resume = useCallback(
    async (ticket: StoredTicket, password: string) => {
      send({ type: 'phase', phase: 'keys' })
      let grant: Grant
      try {
        grant = { ticket, ...(await deriveKeys(linkKey, password, ticket.salt)), verified: false }
      } catch (error) {
        send({ type: 'resume_failed', ticket, error })
        return
      }
      await resumeGrant(grant)
    },
    [linkKey, send, resumeGrant],
  )

  return { state, load, loadInfo, unlock, resume, resumeGrant }
}
