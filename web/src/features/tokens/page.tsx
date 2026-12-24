import { KeyRound, Plus } from 'lucide-react'
import { useState } from 'react'
import { Button } from '../../components/button'
import { ConfirmDialog } from '../../components/dialog'
import { PageHeading, SectionHeading } from '../../components/heading'
import { ErrorNotice, LoadState } from '../../components/notice'
import { SHEET } from '../../components/sheet'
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
        <SectionHeading
          id="tokens-title"
          count={data?.tokens.length}
          aside={
            // Wax is kept for the dialog, where the token is really made.
            <Button onClick={() => setDialog('create')}>
              <Plus aria-hidden />
              {t('tokens.create')}
            </Button>
          }
        >
          {t('tokens.list')}
        </SectionHeading>
        {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
        {data?.tokens.length === 0 && (
          <p className="rounded-sheet border border-dashed border-edge px-5 py-6 text-muted">{t('tokens.empty')}</p>
        )}
        {data && data.tokens.length > 0 && (
          <ul className={`${SHEET} divide-y divide-line`}>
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
    <li className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-3 px-4 py-4 sm:grid-cols-[auto_minmax(0,1fr)_auto] sm:px-6">
      <span
        aria-hidden="true"
        className="grid size-9 place-items-center self-start rounded-full bg-flap text-muted shadow-[inset_0_0_0_1px_var(--line)]"
      >
        <KeyRound className="size-[1.125rem]" />
      </span>
      <div className="grid min-w-0 gap-0.5">
        <h3 className="text-base break-words">{token.name}</h3>
        <p>{token.scopes.map((scope) => scopeText(scope, i18n)).join(', ')}</p>
        <p className="flex flex-wrap gap-x-4 gap-y-0.5 text-sm text-muted tabular-nums">
          <span className={expired ? 'font-semibold text-wax-text' : ''}>
            {expiresAt
              ? t(expired ? 'tokens.expired' : 'tokens.expires', { time: dateTime(expiresAt) })
              : t('tokens.noExpiry')}
          </span>
          <span>{lastUsedAt ? t('tokens.lastUsed', { time: dateTime(lastUsedAt) }) : t('tokens.neverUsed')}</span>
          <span>{t('tokens.created', { time: dateTime(token.createdAt) })}</span>
        </p>
      </div>
      <Button
        onClick={onRevoke}
        aria-label={t('tokens.revokeFor', { name: token.name })}
        className="col-start-2 justify-self-start sm:col-start-3"
      >
        {t('tokens.revoke')}
      </Button>
    </li>
  )
}
