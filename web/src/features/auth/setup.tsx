import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import { AuthPage } from './auth-page'
import { NewAccountForm } from './new-account-form'

export function SetupPage() {
  const { t } = useI18n()
  return (
    <AuthPage title={t('setup.title')} intro={t('setup.intro')}>
      <NewAccountForm withToken submitLabel={t('setup.submit')} create={api.setup} />
    </AuthPage>
  )
}
