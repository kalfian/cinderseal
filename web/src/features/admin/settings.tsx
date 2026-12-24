import { Check } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { CONTROL, Field } from '../../components/field'
import { Form } from '../../components/form'
import { PageHeading, SectionHeading } from '../../components/heading'
import { ErrorNotice, LoadState } from '../../components/notice'
import { Sheet } from '../../components/sheet'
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
    <div className="grid max-w-2xl gap-6">
      <PageHeading title={t('admin.settings')}>{t('settings.intro')}</PageHeading>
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
  const save = useRef<HTMLButtonElement>(null)
  const wasBusy = useRef(false)
  // A busy button is disabled, which drops the focus. It comes back once the answer is there.
  useEffect(() => {
    if (wasBusy.current && !busy && document.activeElement === document.body) save.current?.focus()
    wasBusy.current = busy
  }, [busy])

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
    <Form errors={errors} onSubmit={submit} className="gap-6">
      <Sheet className="grid gap-9 p-5 sm:p-8">
        <section aria-labelledby="settings-accounts" className="grid gap-4">
          <SectionHeading id="settings-accounts">{t('settings.accounts')}</SectionHeading>
          <label
            className={
              'flex items-start gap-3 rounded-base border border-edge bg-field px-3.5 py-3 transition-colors duration-100 hover:border-ink ' +
              'has-checked:border-ink has-checked:shadow-[inset_0_0_0_1px_var(--ink)] ' +
              'has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink'
            }
          >
            <input
              type="checkbox"
              aria-label={t('settings.registration')}
              aria-describedby="registration-hint"
              checked={registrationOpen}
              onChange={(event) => setRegistrationOpen(event.target.checked)}
              className="mt-[0.1875rem] size-[1.125rem] shrink-0 accent-wax outline-none"
            />
            <span className="min-w-0">
              <span className="block font-semibold">{t('settings.registration')}</span>
              <span id="registration-hint" className="block text-sm text-muted">
                {t('settings.registrationHint')}
              </span>
            </span>
          </label>
        </section>
        <section aria-labelledby="settings-storage" className="grid gap-5">
          <SectionHeading id="settings-storage">{t('settings.storage')}</SectionHeading>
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
          <p className="text-sm text-muted">{t('settings.note')}</p>
        </section>
      </Sheet>
      {/* The answer to saving appears beside the button, where the eyes and the thumb already are. */}
      <div className="grid gap-4">
        <ErrorNotice error={error} />
        <div className="flex flex-wrap items-center gap-x-5 gap-y-3">
          <Button ref={save} type="submit" look="wax" busy={busy} className="max-sm:w-full sm:min-w-40">
            {t('action.save')}
          </Button>
          <p role="status" className="flex items-center gap-2 font-semibold empty:hidden">
            {saved && (
              <>
                <Check aria-hidden className="size-5 shrink-0 text-muted" />
                {t('settings.saved')}
              </>
            )}
          </p>
        </div>
      </div>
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
        <div className="flex gap-2 sm:max-w-xs">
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
