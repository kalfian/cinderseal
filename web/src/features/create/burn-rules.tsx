import { Choices } from '../../components/choices'
import { CONTROL, Field, TextField } from '../../components/field'
import { useI18n } from '../../i18n'
import type { Limits } from '../../lib/api-types'
import type { Draft, ExpiryUnit } from '../../lib/seal-rules'

const EXPIRY_PRESETS = [3600, 86400, 7 * 86400, 30 * 86400]

interface Props {
  draft: Draft
  limits: Limits
  error?: string
  onChange: (change: Partial<Draft>) => void
}

export function ExpiryChoice({ draft, limits, error, onChange }: Props) {
  const { t, duration } = useI18n()
  const presets = [...new Set([...EXPIRY_PRESETS, limits.defaultExpirySeconds])]
    .filter((seconds) => seconds <= limits.maxExpirySeconds)
    .sort((a, b) => a - b)
  return (
    <Choices
      legend={t('create.expiry')}
      value={draft.expiry}
      onChange={(expiry) => onChange({ expiry })}
      options={[
        ...presets.map((seconds) => ({
          value: String(seconds),
          label: seconds === 86400 ? t('create.expiry.day') : duration(seconds),
        })),
        { value: 'custom', label: t('create.expiry.custom') },
      ]}
    >
      {draft.expiry === 'custom' && (
        <div className="grid grid-cols-2 items-start gap-3">
          <TextField
            label={t('create.expiry.amount')}
            value={draft.expiryAmount}
            onChange={(event) => onChange({ expiryAmount: event.target.value })}
            error={error}
            inputMode="numeric"
          />
          <Field label={t('create.expiry.unit')}>
            {(control) => (
              <select
                {...control}
                value={draft.expiryUnit}
                onChange={(event) => onChange({ expiryUnit: event.target.value as ExpiryUnit })}
                className={CONTROL}
              >
                <option value="minutes">{t('create.unit.minutes')}</option>
                <option value="hours">{t('create.unit.hours')}</option>
                <option value="days">{t('create.unit.days')}</option>
              </select>
            )}
          </Field>
        </div>
      )}
    </Choices>
  )
}

export function ViewsChoice({ draft, error, onChange }: Omit<Props, 'limits'>) {
  const { t } = useI18n()
  return (
    <Choices
      legend={t('create.views')}
      value={draft.views}
      onChange={(views) => onChange({ views })}
      options={[
        { value: 'none', label: t('create.views.none') },
        { value: 'once', label: t('create.views.once') },
        { value: 'custom', label: t('create.views.custom') },
      ]}
    >
      {draft.views === 'custom' && (
        <TextField
          label={t('create.views.amount')}
          value={draft.viewsAmount}
          onChange={(event) => onChange({ viewsAmount: event.target.value })}
          error={error}
          inputMode="numeric"
        />
      )}
    </Choices>
  )
}
