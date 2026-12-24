import { RefreshCw } from 'lucide-react'
import { useState } from 'react'
import { Button } from '../../components/button'
import { Choices } from '../../components/choices'
import { CopyButton } from '../../components/copy'
import { PasswordField } from '../../components/field'
import { useI18n } from '../../i18n'
import { generatePassword } from '../../lib/crypto'

export type PasswordSource = 'auto' | 'manual'

export function PasswordChoice({
  source,
  password,
  error,
  onChange,
}: {
  source: PasswordSource
  password: string
  error?: string
  onChange: (source: PasswordSource, password: string) => void
}) {
  const { t } = useI18n()
  const [regenerated, setRegenerated] = useState(false)
  return (
    <div className="grid gap-3">
      <Choices
        legend={t('create.password.source')}
        value={source}
        onChange={(next) => {
          setRegenerated(false)
          onChange(next, next === 'auto' ? generatePassword() : '')
        }}
        options={[
          { value: 'auto', label: t('create.password.auto') },
          { value: 'manual', label: t('create.password.manual') },
        ]}
      />
      <PasswordField
        // A new field for each source, so a shown password is hidden again.
        key={source}
        label={t('create.password')}
        hint={t(source === 'auto' ? 'create.password.autoHint' : 'create.password.manualHint')}
        value={password}
        readOnly={source === 'auto'}
        onChange={(event) => onChange('manual', event.target.value)}
        error={error}
        autoComplete={source === 'auto' ? 'off' : 'new-password'}
      />
      {source === 'auto' && (
        <div className="grid gap-2 sm:grid-cols-2">
          <CopyButton text={password} label={t('result.copyPassword')} />
          <Button
            onClick={() => {
              setRegenerated(true)
              onChange('auto', generatePassword())
            }}
          >
            <RefreshCw aria-hidden />
            {t('create.password.regenerate')}
          </Button>
          <span role="status" className="sr-only">
            {regenerated && t('create.password.regenerated')}
          </span>
        </div>
      )}
    </div>
  )
}
