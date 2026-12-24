import { useState } from 'react'
import { Acknowledge } from '../../components/acknowledge'
import { Button } from '../../components/button'
import { Choices, MultiChoices } from '../../components/choices'
import { CopyButton } from '../../components/copy'
import { Dialog, DIALOG_ACTIONS } from '../../components/dialog'
import { TextField } from '../../components/field'
import { Form } from '../../components/form'
import { ErrorNotice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { onlyErrors } from '../../lib/account-rules'
import { api } from '../../lib/api'
import type { TokenScope } from '../../lib/api-types'
import { useAction } from '../../lib/hooks'
import { parseWhole } from '../../lib/seal-rules'
import { scopeHint, SCOPES, scopeText } from './scopes'

const MAX_NAME = 60
const MAX_DAYS = 365
const PRESET_DAYS = ['30', '90', '365'] as const
type Expiry = (typeof PRESET_DAYS)[number] | 'custom' | 'none'

/** `onClose` is told whether a token was created. */
export function CreateTokenDialog({ onClose }: { onClose: (created: boolean) => void }) {
  const [issued, setIssued] = useState<{ name: string; secret: string }>()
  return issued ? (
    <TokenSecret {...issued} onDone={() => onClose(true)} />
  ) : (
    <TokenForm onIssued={(name, secret) => setIssued({ name, secret })} onCancel={() => onClose(false)} />
  )
}

function TokenForm({ onIssued, onCancel }: { onIssued: (name: string, secret: string) => void; onCancel: () => void }) {
  const i18n = useI18n()
  const { t, duration } = i18n
  const [name, setName] = useState('')
  // Opening seals is left out: few integrations need it, and it reaches contents of other people.
  const [scopes, setScopes] = useState<TokenScope[]>(['seals:read', 'seals:write'])
  const [expiry, setExpiry] = useState<Expiry>('90')
  const [days, setDays] = useState('180')
  const [errors, setErrors] = useState<ReturnType<typeof validate>>()
  const { busy, error, run } = useAction()

  const expiresInDays = expiry === 'none' ? null : parseWhole(expiry === 'custom' ? days : expiry, 1, MAX_DAYS)

  function validate() {
    const length = [...name.trim()].length
    return onlyErrors({
      name: length < 1 || length > MAX_NAME ? t('invalid.tokenName') : undefined,
      scopes: scopes.length === 0 ? t('invalid.scopes') : undefined,
      days: expiresInDays === undefined ? t('invalid.number', { min: 1, max: MAX_DAYS }) : undefined,
    })
  }

  async function submit() {
    const found = validate()
    setErrors(found)
    if (found || expiresInDays === undefined) return
    await run(async () => {
      const { token, secret } = await api.createToken({ name: name.trim(), scopes, expiresInDays })
      onIssued(token.name, secret)
    })
  }

  return (
    <Dialog title={t('tokens.create')} onClose={onCancel}>
      <Form errors={errors} onSubmit={submit}>
        <ErrorNotice error={error} />
        <TextField
          data-autofocus
          label={t('tokens.name')}
          hint={t('tokens.nameHint')}
          value={name}
          onChange={(event) => setName(event.target.value)}
          error={errors?.name}
          autoComplete="off"
        />
        <MultiChoices
          legend={t('tokens.scopes')}
          values={scopes}
          onChange={setScopes}
          error={errors?.scopes}
          options={SCOPES.map((scope) => ({
            value: scope,
            label: scopeText(scope, i18n),
            hint: scopeHint(scope, i18n),
          }))}
        />
        <Choices
          legend={t('tokens.expiry')}
          value={expiry}
          onChange={setExpiry}
          options={[
            ...PRESET_DAYS.map((value) => ({ value, label: duration(Number(value) * 86400) })),
            { value: 'custom', label: t('create.expiry.custom') },
            { value: 'none', label: t('tokens.expiry.none') },
          ]}
        >
          {expiry === 'custom' && (
            <TextField
              label={t('tokens.expiry.days')}
              value={days}
              onChange={(event) => setDays(event.target.value)}
              error={errors?.days}
              inputMode="numeric"
            />
          )}
          {expiry === 'none' && <p className="text-sm text-muted">{t('tokens.expiry.noneHint')}</p>}
        </Choices>
        <div className={DIALOG_ACTIONS}>
          <Button onClick={onCancel}>{t('action.cancel')}</Button>
          <Button type="submit" look="wax" busy={busy}>
            {t('tokens.create')}
          </Button>
        </div>
      </Form>
    </Dialog>
  )
}

/** No onClose for the dialog itself: Escape must not throw away a token that is shown once. */
function TokenSecret({ name, secret, onDone }: { name: string; secret: string; onDone: () => void }) {
  const { t } = useI18n()
  return (
    <Dialog title={t('tokens.secret.title')}>
      <div className="grid gap-5">
        <p>{t('tokens.secret.body', { name })}</p>
        <div className="flex flex-wrap items-center gap-3 rounded-base border border-line bg-field p-3">
          <code aria-label={t('tokens.secret.label')} className="basis-full font-mono break-all select-all">
            {secret}
          </code>
          <CopyButton text={secret} label={t('tokens.secret.copy')} look="wax" className="w-full" />
        </div>
        <Acknowledge
          label={t('tokens.secret.ack')}
          reminder={t('tokens.secret.ackFirst')}
          leaveTitle={t('result.leave.title')}
          leaveBody={t('tokens.secret.leaveBody')}
          onDone={onDone}
        />
      </div>
    </Dialog>
  )
}
