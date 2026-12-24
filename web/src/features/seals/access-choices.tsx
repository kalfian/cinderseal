import { Choices } from '../../components/choices'
import { useI18n } from '../../i18n'
import type { Access } from '../../lib/api-types'

export function AccessChoices({ value, onChange }: { value: Access; onChange: (access: Access) => void }) {
  const { t } = useI18n()
  return (
    <Choices
      legend={t('create.access')}
      value={value}
      onChange={onChange}
      options={[
        { value: 'login', label: t('create.access.login'), hint: t('create.access.loginHint') },
        { value: 'public', label: t('create.access.public'), hint: t('create.access.publicHint') },
      ]}
    />
  )
}
