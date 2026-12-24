import { useCallback, useEffect, useReducer, useRef } from 'react'
import { api } from '../../lib/api'
import type { SealInfo } from '../../lib/api-types'
import { decryptSeal, deriveKeys, deriveLinkProof, isValidLinkKey, SealCryptoError } from '../../lib/crypto'
import { hasCode } from '../../lib/errors'
import { clearTicket, readTicket, storeTicket, type StoredTicket } from '../../lib/tickets'
import { openReducer, type Grant, type OpenEvent, type Refusal } from './machine'

/** Drives one seal link. The link key and password stay in this closure: never stored, logged or sent. */
export function useOpenSeal(sealId: string, linkKey: string) {
  const [state, dispatch] = useReducer(openReducer, { step: 'loading' })
  const mounted = useRef(false)
  const send = useCallback((event: OpenEvent) => {
    if (mounted.current) dispatch(event)
  }, [])

  const loadInfo = useCallback(
    async (refusal?: Refusal) => {
      send({ type: 'load' })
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
    if (ticket) send({ type: 'ticket_found', ticket })
    else void loadInfo()
  }, [sealId, linkKey, loadInfo, send])

  useEffect(() => {
    mounted.current = true
    load()
    return () => {
      mounted.current = false
    }
  }, [load])

  const download = useCallback(
    async (grant: Grant, lastView: boolean, onWrongKey: () => void) => {
      const { ticket, encKey } = grant
      send({ type: 'phase', phase: 'download' })
      let blob: ArrayBuffer
      try {
        blob = await api.downloadBlob(sealId, ticket.ticket, ticket.sizeBytes, (progress) =>
          send({ type: 'progress', progress }),
        )
      } catch (error) {
        // The answer for an expired ticket, and for a seal burned in the meantime.
        if (hasCode(error, 'seal_unavailable')) {
          clearTicket(sealId)
          await loadInfo({ kind: 'ticket_expired' })
        } else {
          send({ type: 'interrupted', grant, error })
        }
        return
      }
      send({ type: 'phase', phase: 'decrypt' })
      try {
        send({ type: 'opened', content: await decryptSeal(blob, encKey, ticket.salt), lastView })
      } catch (error) {
        if (!(error instanceof SealCryptoError)) send({ type: 'interrupted', grant, error })
        else if (error.code === 'decrypt_failed') onWrongKey()
        else send({ type: 'damaged' })
      }
    },
    [sealId, loadInfo, send],
  )

  /** Uses one view when the password is right. */
  const unlock = useCallback(
    async (info: SealInfo, password: string) => {
      send({ type: 'phase', phase: 'keys' })
      const back = (refusal: Refusal, change: Partial<SealInfo> = {}) =>
        send({ type: 'info', info: { ...info, ...change }, now: Date.now(), refusal })
      let grant: Grant
      try {
        const linkProof = await deriveLinkProof(linkKey)
        const { openToken, encKey } = await deriveKeys(linkKey, password, info.salt)
        const ticket = await api.unlock(sealId, { linkProof, openToken })
        grant = { ticket: { ...ticket, salt: info.salt, sizeBytes: info.sizeBytes }, encKey }
      } catch (error) {
        if (hasCode(error, 'wrong_password')) {
          const { attemptsRemaining } = error.fields
          if (attemptsRemaining) back({ kind: 'wrong_password', attemptsRemaining })
          // That was the attempt that locked the seal; the server knows for how long.
          else await loadInfo()
        } else if (hasCode(error, 'seal_locked')) {
          if (error.fields.lockedUntil) back({ kind: 'error', error }, { lockedUntil: error.fields.lockedUntil })
          else await loadInfo()
        } else if (hasCode(error, 'seal_unavailable')) {
          send({ type: 'unavailable' })
        } else {
          const loginNeeded = ['login_required', 'unauthorized', 'password_change_required'].some((c) => hasCode(error, c))
          back({ kind: 'error', error }, loginNeeded ? { loginRequired: true } : {})
        }
        return
      }
      storeTicket(sealId, grant.ticket)
      // The server accepted this password, so a failure to decrypt means the data itself is bad.
      await download(grant, info.viewsRemaining === 1, () => send({ type: 'damaged' }))
    },
    [sealId, linkKey, send, loadInfo, download],
  )

  /** After a reload: the ticket is still good, only the key has to be derived again. */
  const resume = useCallback(
    async (ticket: StoredTicket, password: string) => {
      send({ type: 'phase', phase: 'keys' })
      let grant: Grant
      try {
        grant = { ticket, encKey: (await deriveKeys(linkKey, password, ticket.salt)).encKey }
      } catch (error) {
        send({ type: 'resume_failed', ticket, error })
        return
      }
      await download(grant, false, () => send({ type: 'resume_failed', ticket, wrong: true }))
    },
    [linkKey, send, download],
  )

  const retryDownload = useCallback(
    (grant: Grant) =>
      download(grant, false, () => send({ type: 'resume_failed', ticket: grant.ticket, wrong: true })),
    [download, send],
  )

  return { state, load, loadInfo, unlock, resume, retryDownload }
}
