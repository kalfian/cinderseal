import type { Translator } from '../../i18n'
import type { TokenScope } from '../../lib/api-types'

const NAMES = { 'seals:read': 'read', 'seals:write': 'write', 'seals:open': 'open' } as const satisfies Record<
  TokenScope,
  string
>
export const SCOPES = Object.keys(NAMES) as TokenScope[]

export const scopeHint = (scope: TokenScope, { t }: Translator) => t(`tokens.scope.${NAMES[scope]}Hint`)

/** An unknown scope from a newer server is shown as it is. */
export function scopeText(scope: string, { t }: Translator): string {
  return Object.hasOwn(NAMES, scope) ? t(`tokens.scope.${NAMES[scope as TokenScope]}`) : scope
}
