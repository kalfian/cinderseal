import type { Translator } from '../../i18n'
import type { SealFacts } from '../../lib/api-types'

export const secondsLeft = (expiresAt: string, now: number) => (Date.parse(expiresAt) - now) / 1000

export function timeLeft(seal: SealFacts, now: number, { t, duration }: Translator): string {
  const seconds = secondsLeft(seal.expiresAt, now)
  return seconds > 0 ? t('seal.timeLeft', { time: duration(seconds) }) : t('seal.expiring')
}

export const accessText = (seal: SealFacts, { t }: Translator) => t(`seal.access.${seal.access}`)

export function viewsText(seal: SealFacts, { t, plural }: Translator): string {
  return seal.maxViews === null
    ? plural('seal.views', seal.viewCount)
    : t('seal.viewsOf', { count: seal.viewCount, max: seal.maxViews })
}

/** `viewer` decides whether "owner" means you. */
export function burnText(seal: SealFacts, { t }: Translator, viewer: 'owner' | 'admin' = 'owner'): string {
  if (!seal.burnReason) return t('seals.burned')
  if (seal.burnReason === 'owner' && viewer === 'admin') return t('adminSeals.burnedByOwner')
  return t(`seal.burned.${seal.burnReason}`)
}
