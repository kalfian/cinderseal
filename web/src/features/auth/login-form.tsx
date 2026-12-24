import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { PasswordField, TextField } from '../../components/field'
import { Form } from '../../components/form'
import { ErrorNotice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { normalizeUsername, onlyErrors } from '../../lib/account-rules'
import { api } from '../../lib/api'
import type { User } from '../../lib/api-types'
import { useAction } from '../../lib/hooks'

/** Used on the login page and wherever a session is needed without leaving the page. */
export function LoginForm({
  onSuccess,
  onTemporaryPassword,
}: {
  onSuccess?: () => void
  /** Called instead of signing in, because signing in would replace the whole page with the password change. */
  onTemporaryPassword?: (user: User) => void
}) {
  const { t } = useI18n()
  const { signIn } = useSession()
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [errors, setErrors] = useState<ReturnType<typeof validate>>()
  const { busy, error, run } = useAction()

  function validate() {
    return onlyErrors({
      username: username.trim() ? undefined : t('invalid.required'),
      password: password ? undefined : t('invalid.required'),
    })
  }

  async function submit() {
    const found = validate()
    setErrors(found)
    if (found) return
    await run(async () => {
      const { user } = await api.login({ username: normalizeUsername(username), password })
      if (user.mustChangePassword && onTemporaryPassword) {
        onTemporaryPassword(user)
        return
      }
      signIn(user)
      onSuccess?.()
    })
  }

  return (
    <Form errors={errors} onSubmit={submit}>
      <ErrorNotice error={error} />
      <TextField
        label={t('account.username')}
        value={username}
        onChange={(event) => setUsername(event.target.value)}
        error={errors?.username}
        autoComplete="username"
        autoCapitalize="none"
        spellCheck={false}
      />
      <PasswordField
        label={t('account.password')}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={errors?.password}
        autoComplete="current-password"
      />
      <Button type="submit" look="wax" busy={busy} className="mt-1">
        {t('login.submit')}
      </Button>
    </Form>
  )
}
