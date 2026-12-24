import { Plus } from 'lucide-react'
import { useState } from 'react'
import { Button } from '../../components/button'
import { ConfirmDialog } from '../../components/dialog'
import { PageHeading } from '../../components/heading'
import { ErrorNotice, LoadState } from '../../components/notice'
import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import type { ApiToken } from '../../lib/api-types'
import { useLoad } from '../../lib/hooks'
import { CreateTokenDialog } from './create-dialog'
import { McpGuide } from './mcp-guide'
import { scopeText } from './scopes'

export function TokensPage() {
  const { t } = useI18n()
  const { data, error, reload } = useLoad(api.tokens)
  const [dialog, setDialog] = useState<'create' | ApiToken>()

  return (
    <div className="grid gap-12">
      {/* A revoked row takes the focus with it: the new key gives it back to the heading. */}
      <PageHeading key={data?.tokens.length} title={t('tokens.title')}>
        {t('tokens.intro')}
      </PageHeading>
      <section aria-labelledby="tokens-title" className="grid gap-4">
        <div className="flex flex-wrap items-end justify-between gap-4 border-b-2 border-ink pb-3">
          <h2 id="tokens-title" className="text-lg">
            {t('tokens.list')}
          </h2>
          <Button look="wax" onClick={() => setDialog('create')}>
            <Plus aria-hidden />
            {t('tokens.create')}
          </Button>
        </div>
        {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
        {data?.tokens.length === 0 && <p className="text-muted">{t('tokens.empty')}</p>}
        {data && data.tokens.length > 0 && (
          <ul>
            {data.tokens.map((token) => (
              <TokenRow key={token.id} token={token} onRevoke={() => setDialog(token)} />
            ))}
          </ul>
        )}
      </section>
      <McpGuide />
      {dialog === 'create' && (
        <CreateTokenDialog
          onClose={(created) => {
            setDialog(undefined)
            if (created) reload()
          }}
        />
      )}
      {typeof dialog === 'object' && (
        <ConfirmDialog
          title={t('tokens.revoke.title', { name: dialog.name })}
          body={t('tokens.revoke.body')}
          confirm={t('tokens.revoke.confirm')}
          onConfirm={async () => {
            await api.revokeToken(dialog.id)
            setDialog(undefined)
            reload()
          }}
          onClose={() => setDialog(undefined)}
        />
      )}
    </div>
  )
}

function TokenRow({ token, onRevoke }: { token: ApiToken; onRevoke: () => void }) {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { expiresAt, lastUsedAt } = token
  const [expired] = useState(() => expiresAt !== null && Date.parse(expiresAt) <= Date.now())
  return (
    <li className="flex flex-wrap items-center gap-x-6 gap-y-3 border-t border-line py-4 first:border-t-0">
      <div className="min-w-0 flex-1 basis-64">
        <h3 className="text-base break-words">{token.name}</h3>
        <p>{token.scopes.map((scope) => scopeText(scope, i18n)).join(', ')}</p>
        <p className="flex flex-wrap gap-x-4 text-sm text-muted tabular-nums">
          <span className={expired ? 'font-semibold text-wax-text' : ''}>
            {expiresAt
              ? t(expired ? 'tokens.expired' : 'tokens.expires', { time: dateTime(expiresAt) })
              : t('tokens.noExpiry')}
          </span>
          <span>{lastUsedAt ? t('tokens.lastUsed', { time: dateTime(lastUsedAt) }) : t('tokens.neverUsed')}</span>
          <span>{t('tokens.created', { time: dateTime(token.createdAt) })}</span>
        </p>
      </div>
      <Button onClick={onRevoke} aria-label={t('tokens.revokeFor', { name: token.name })}>
        {t('tokens.revoke')}
      </Button>
    </li>
  )
}
