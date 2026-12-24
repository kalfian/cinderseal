import { messages, type MessageKey, type Translator } from '../../i18n'

type ActionKey = Extract<MessageKey, `audit.action.${string}`>

/** Actions a newer server added still read as words: "quota_raised" becomes "Quota raised". */
export function auditActionText(action: string, { t }: Translator): string {
  const key = `audit.action.${action}`
  if (Object.hasOwn(messages.en, key)) return t(key as ActionKey)
  const words = action.replaceAll('_', ' ').trim()
  return words.charAt(0).toUpperCase() + words.slice(1)
}
