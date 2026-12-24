import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { Choices } from '../../components/choices'
import { Dialog, DIALOG_ACTIONS } from '../../components/dialog'
import { TextField } from '../../components/field'
import { Form } from '../../components/form'
import { ErrorNotice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { onlyErrors } from '../../lib/account-rules'
import { api } from '../../lib/api'
import type { Seal, SealPatch } from '../../lib/api-types'
import { toLocalInput } from '../../lib/format'
import { useAction } from '../../lib/hooks'
import { MAX_LABEL, parseWhole } from '../../lib/seal-rules'
import { AccessChoices } from './access-choices'

export function EditDialog({ seal, onClose, onSaved }: { seal: Seal; onClose: () => void; onSaved: () => void }) {
  const { t, dateTime } = useI18n()
  const { limits } = useSession().status
  const [label, setLabel] = useState(seal.label)
  const [access, setAccess] = useState(seal.access)
  const [limited, setLimited] = useState<'none' | 'custom'>(seal.maxViews === null ? 'none' : 'custom')
  const [views, setViews] = useState(String(seal.maxViews ?? seal.viewCount + 1))
  const [expiry, setExpiry] = useState(toLocalInput(seal.expiresAt))
  const [errors, setErrors] = useState<ReturnType<typeof validate>>()
  const { busy, error, run } = useAction()

  const latest = new Date(Date.parse(seal.createdAt) + limits.maxExpirySeconds * 1000).toISOString()
  // The input has minute precision, so an untouched field must not count as a change.
  const expiryChanged = expiry !== toLocalInput(seal.expiresAt)

  // The server keeps the limit, so that an opened link never works again.
  const single = seal.maxViews === 1

  function maxViews() {
    if (single) return 1
    return limited === 'none' ? null : parseWhole(views, seal.viewCount + 1, limits.maxViews)
  }

  function validate() {
    const time = Date.parse(expiry)
    return onlyErrors({
      label: [...label.trim()].length > MAX_LABEL ? t('invalid.label') : undefined,
      views:
        maxViews() === undefined ? t('invalid.number', { min: seal.viewCount + 1, max: limits.maxViews }) : undefined,
      expiry:
        expiryChanged && !(time > Date.now() && time <= Date.parse(latest))
          ? t('invalid.expiryDate', { max: dateTime(latest) })
          : undefined,
    })
  }

  async function submit() {
    const found = validate()
    setErrors(found)
    if (found) return
    const patch: SealPatch = {}
    if (label.trim() !== seal.label) patch.label = label.trim()
    if (access !== seal.access) patch.access = access
    if (maxViews() !== seal.maxViews) patch.maxViews = maxViews()
    if (expiryChanged) patch.expiresAt = new Date(expiry).toISOString()
    if (Object.keys(patch).length === 0) {
      onClose()
      return
    }
    if (await run(() => api.updateSeal(seal.id, patch))) onSaved()
  }

  return (
    <Dialog title={t('detail.edit.title')} onClose={onClose}>
      <Form errors={errors} onSubmit={submit}>
        <ErrorNotice error={error} />
        <TextField
          data-autofocus
          label={t('create.label')}
          hint={t('create.labelHint')}
          value={label}
          onChange={(event) => setLabel(event.target.value)}
          error={errors?.label}
          autoComplete="off"
        />
        <AccessChoices value={access} onChange={setAccess} />
        {single && <p className="text-sm text-muted">{t('detail.edit.oneView')}</p>}
        {!single && (
          <Choices
            legend={t('create.views')}
            value={limited}
            onChange={setLimited}
            options={[
              { value: 'none', label: t('create.views.none') },
              // Opened too often already for any limit the server accepts.
              ...(seal.viewCount < limits.maxViews
                ? [{ value: 'custom' as const, label: t('create.views.custom') }]
                : []),
            ]}
          />
        )}
        {!single && limited === 'custom' && (
          <TextField
            label={t('create.views.amount')}
            value={views}
            onChange={(event) => setViews(event.target.value)}
            error={errors?.views}
            inputMode="numeric"
          />
        )}
        <TextField
          type="datetime-local"
          label={t('detail.expires')}
          value={expiry}
          min={toLocalInput(new Date().toISOString())}
          max={toLocalInput(latest)}
          onChange={(event) => setExpiry(event.target.value)}
          error={errors?.expiry}
        />
        <div className={DIALOG_ACTIONS}>
          <Button onClick={onClose}>{t('action.cancel')}</Button>
          <Button type="submit" look="wax" busy={busy}>
            {t('action.save')}
          </Button>
        </div>
      </Form>
    </Dialog>
  )
}
