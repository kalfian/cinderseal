import type { SealInfo } from '../../lib/api-types'
import type { SealContent } from '../../lib/crypto'
import type { StoredTicket } from '../../lib/tickets'

/** Everything needed to go on without another view or another key derivation. Memory only. */
export interface Grant {
  ticket: StoredTicket
  openToken: string
  encKey: CryptoKey
  /** The server accepted this password, so a failure to decrypt means that the data itself is bad. */
  verified: boolean
}

/** Why the password form is shown again. */
export type Refusal =
  | { kind: 'wrong_password'; attemptsRemaining: number }
  | { kind: 'ticket_expired' }
  | { kind: 'error'; error: unknown }

export type Phase = 'keys' | 'retry' | 'download' | 'decrypt'

export type OpenState =
  | { step: 'loading' }
  | { step: 'bad_link' }
  | { step: 'load_failed'; error: unknown }
  | { step: 'unavailable' }
  | { step: 'unsupported' }
  | { step: 'sealed'; info: SealInfo; refusal?: Refusal }
  | { step: 'locked'; info: SealInfo; until: string }
  /** This tab broke the seal, or may have, but a reload lost the key. */
  | { step: 'resume'; ticket: StoredTicket; wrong?: true; error?: unknown }
  | { step: 'working'; phase: Phase; progress?: number }
  | { step: 'interrupted'; grant: Grant; error: unknown }
  | { step: 'opened'; content: SealContent; lastView: boolean }
  | { step: 'damaged' }

export type OpenEvent =
  | { type: 'load' }
  | { type: 'bad_link' }
  | { type: 'load_failed'; error: unknown }
  | { type: 'unavailable' }
  | { type: 'info'; info: SealInfo; now: number; refusal?: Refusal }
  | { type: 'ticket_found'; ticket: StoredTicket }
  | { type: 'resume_failed'; ticket: StoredTicket; wrong?: true; error?: unknown }
  | { type: 'phase'; phase: Phase }
  | { type: 'progress'; progress: number }
  | { type: 'interrupted'; grant: Grant; error: unknown }
  | { type: 'opened'; content: SealContent; lastView: boolean }
  | { type: 'damaged' }

const SUPPORTED_CRYPTO_VERSION = 1

export function openReducer(state: OpenState, event: OpenEvent): OpenState {
  switch (event.type) {
    case 'load':
      return { step: 'loading' }
    case 'info': {
      const { info, now, refusal } = event
      // Checked before anything asks for the password.
      if (info.cryptoVersion !== SUPPORTED_CRYPTO_VERSION) return { step: 'unsupported' }
      if (info.lockedUntil && Date.parse(info.lockedUntil) > now) {
        return { step: 'locked', info, until: info.lockedUntil }
      }
      return { step: 'sealed', info, refusal }
    }
    case 'ticket_found':
      return { step: 'resume', ticket: event.ticket }
    case 'resume_failed':
      return { step: 'resume', ticket: event.ticket, wrong: event.wrong, error: event.error }
    case 'phase':
      return { step: 'working', phase: event.phase }
    case 'progress':
      return state.step === 'working' ? { ...state, progress: event.progress } : state
    case 'interrupted':
      return { step: 'interrupted', grant: event.grant, error: event.error }
    case 'opened':
      return { step: 'opened', content: event.content, lastView: event.lastView }
    case 'load_failed':
      return { step: 'load_failed', error: event.error }
    case 'bad_link':
    case 'unavailable':
    case 'damaged':
      return { step: event.type }
  }
}
