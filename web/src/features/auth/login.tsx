import { Bot } from 'lucide-react'
import { useSession } from '../../app/session'
import { TextLink } from '../../components/button'
import { Notice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { AuthPage } from './auth-page'
import { LoginForm } from './login-form'

export function LoginPage() {
  const { t } = useI18n()
  const { status, ended } = useSession()
  return (
    <AuthPage title={t('login.title')}>
      {ended && <Notice>{t('login.ended')}</Notice>}
      <LoginForm />
      <div className="grid justify-items-start border-t border-line pt-4">
        <p className="text-muted">
          {status.registrationOpen ? (
            <>
              {t('login.noAccount')} <TextLink to="/register">{t('login.register')}</TextLink>
            </>
          ) : (
            t('login.closed')
          )}
        </p>
        <TextLink to="/integrations" className="text-sm text-muted">
          <Bot aria-hidden className="size-4" />
          {t('mcp.title')}
        </TextLink>
      </div>
    </AuthPage>
  )
}
