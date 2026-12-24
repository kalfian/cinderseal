import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { CONTROL, Field } from '../../components/field'
import { Form } from '../../components/form'
import { PageHeading } from '../../components/heading'
import { ErrorNotice, LoadState, Notice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { onlyErrors } from '../../lib/account-rules'
import { api } from '../../lib/api'
import type { Settings } from '../../lib/api-types'
import { GIB, MIB } from '../../lib/format'
import { useAction, useLoad } from '../../lib/hooks'
import { parseSize, splitSize, type SizeInput } from './size-input'

export function SettingsPage() {
  const { t } = useI18n()
  const { data, error, reload } = useLoad(api.admin.settings)
  return (
    <div className="grid max-w-xl gap-6">
      <PageHeading title={t('admin.settings')}>{t('settings.note')}</PageHeading>
      {data ? <SettingsForm initial={data} /> : <LoadState error={error} retry={reload} />}
    </div>
  )
}

const MAX_QUOTA = 1024 ** 2 * GIB

function SettingsForm({ initial }: { initial: Settings }) {
  const { t, size } = useI18n()
  const { refresh } = useSession()
  const [registrationOpen, setRegistrationOpen] = useState(initial.registrationOpen)
  const [maxSeal, setMaxSeal] = useState(() => splitSize(initial.maxSealBytes))
  const [userQuota, setUserQuota] = useState(() => splitSize(initial.userQuotaBytes))
  const [serverQuota, setServerQuota] = useState(() => splitSize(initial.serverQuotaBytes))
  const [errors, setErrors] = useState<ReturnType<typeof validate>>()
  const [saved, setSaved] = useState(false)
  const { busy, error, run } = useAction()

  function validate() {
    const range = (input: SizeInput, min: number, max: number) =>
      parseSize(input, min, max) === undefined ? t('invalid.size', { min: size(min), max: size(max) }) : undefined
    return onlyErrors({
      maxSeal: range(maxSeal, MIB, 100 * MIB),
      userQuota: range(userQuota, MIB, MAX_QUOTA),
      serverQuota: range(serverQuota, MIB, MAX_QUOTA),
    })
  }

  async function submit() {
    setSaved(false)
    const found = validate()
    setErrors(found)
    if (found) return
    const done = await run(async () => {
      await api.admin.updateSettings({
        registrationOpen,
        maxSealBytes: parseSize(maxSeal, MIB, 100 * MIB),
        userQuotaBytes: parseSize(userQuota, MIB, MAX_QUOTA),
        serverQuotaBytes: parseSize(serverQuota, MIB, MAX_QUOTA),
      })
      await refresh()
    })
    setSaved(done)
  }

  return (
    <Form errors={errors} onSubmit={submit}>
      <ErrorNotice error={error} />
      {saved && <Notice>{t('settings.saved')}</Notice>}
      <label className="flex items-start gap-3 rounded-base border border-edge bg-field p-4 hover:border-ink">
        <input
          type="checkbox"
          aria-label={t('settings.registration')}
          aria-describedby="registration-hint"
          checked={registrationOpen}
          onChange={(event) => setRegistrationOpen(event.target.checked)}
          className="mt-0.5 size-5 shrink-0 accent-wax"
        />
        <span>
          <span className="block font-semibold">{t('settings.registration')}</span>
          <span id="registration-hint" className="block text-sm text-muted">
            {t('settings.registrationHint')}
          </span>
        </span>
      </label>
      <SizeField
        label={t('settings.maxSeal')}
        hint={t('settings.maxSealHint')}
        value={maxSeal}
        onChange={setMaxSeal}
        error={errors?.maxSeal}
      />
      <SizeField
        label={t('settings.userQuota')}
        value={userQuota}
        onChange={setUserQuota}
        error={errors?.userQuota}
      />
      <SizeField
        label={t('settings.serverQuota')}
        value={serverQuota}
        onChange={setServerQuota}
        error={errors?.serverQuota}
      />
      <Button type="submit" look="wax" busy={busy} className="sm:justify-self-start">
        {t('action.save')}
      </Button>
    </Form>
  )
}

function SizeField({
  label,
  hint,
  error,
  value,
  onChange,
}: {
  label: string
  hint?: string
  error?: string
  value: SizeInput
  onChange: (value: SizeInput) => void
}) {
  const { t } = useI18n()
  return (
    <Field label={label} hint={hint} error={error}>
      {(control) => (
        <div className="flex max-w-xs gap-2">
          <input
            {...control}
            inputMode="decimal"
            autoComplete="off"
            value={value.amount}
            onChange={(event) => onChange({ ...value, amount: event.target.value })}
            className={CONTROL}
          />
          <select
            aria-label={t('settings.unitFor', { field: label })}
            value={value.unit}
            onChange={(event) => onChange({ ...value, unit: event.target.value as SizeInput['unit'] })}
            className={`${CONTROL} max-w-24`}
          >
            <option>MB</option>
            <option>GB</option>
          </select>
        </div>
      )}
    </Field>
  )
}
