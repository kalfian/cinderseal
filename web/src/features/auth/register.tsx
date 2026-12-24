import { useSession } from '../../app/session'
import { TextLink } from '../../components/button'
import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import { AuthPage } from './auth-page'
import { NewAccountForm } from './new-account-form'

export function RegisterPage() {
  const { t } = useI18n()
  const { status } = useSession()
  return (
    <AuthPage title={t('register.title')} intro={status.registrationOpen ? undefined : t('register.closed')}>
      {status.registrationOpen && (
        <NewAccountForm
          submitLabel={t('register.submit')}
          create={({ username, password }) => api.register({ username, password })}
        />
      )}
      <p className="border-t border-line pt-4 text-muted">
        {t('register.haveAccount')} <TextLink to="/login">{t('login.submit')}</TextLink>
      </p>
    </AuthPage>
  )
}
