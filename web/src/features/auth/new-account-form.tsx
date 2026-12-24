import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { PasswordField, TextField } from '../../components/field'
import { Form } from '../../components/form'
import { ErrorNotice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { normalizeUsername, onlyErrors, passwordError, usernameError } from '../../lib/account-rules'
import type { User } from '../../lib/api-types'
import { useAction } from '../../lib/hooks'

/** Registration, and first-run setup when `withToken` is set. */
export function NewAccountForm({
  withToken = false,
  submitLabel,
  create,
}: {
  withToken?: boolean
  submitLabel: string
  create: (account: { token: string; username: string; password: string }) => Promise<{ user: User }>
}) {
  const { t } = useI18n()
  const { signIn } = useSession()
  const [token, setToken] = useState('')
  const [username, setUsername] = useState('')
  const [password, setPassword] = useState('')
  const [repeat, setRepeat] = useState('')
  const [errors, setErrors] = useState<ReturnType<typeof validate>>()
  const { busy, error, run } = useAction()

  function validate() {
    return onlyErrors({
      token: withToken && !token.trim() ? t('invalid.required') : undefined,
      username: usernameError(username, t),
      password: passwordError(password, t),
      repeat: password === repeat ? undefined : t('invalid.repeat'),
    })
  }

  async function submit() {
    const found = validate()
    setErrors(found)
    if (found) return
    await run(async () => {
      const { user } = await create({ token: token.trim(), username: normalizeUsername(username), password })
      signIn(user)
    })
  }

  return (
    <Form errors={errors} onSubmit={submit}>
      <ErrorNotice error={error} />
      {withToken && (
        <TextField
          label={t('setup.token')}
          hint={t('setup.tokenHint')}
          value={token}
          onChange={(event) => setToken(event.target.value)}
          error={errors?.token}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
          className="font-mono"
        />
      )}
      <TextField
        label={t('account.username')}
        hint={t('account.usernameHint')}
        value={username}
        onChange={(event) => setUsername(event.target.value)}
        error={errors?.username}
        autoComplete="username"
        autoCapitalize="none"
        spellCheck={false}
      />
      <PasswordField
        label={t('account.password')}
        hint={t('account.passwordHint')}
        value={password}
        onChange={(event) => setPassword(event.target.value)}
        error={errors?.password}
        autoComplete="new-password"
      />
      <PasswordField
        label={t('account.repeatPassword')}
        value={repeat}
        onChange={(event) => setRepeat(event.target.value)}
        error={errors?.repeat}
        autoComplete="new-password"
      />
      <Button type="submit" look="wax" busy={busy} className="mt-1">
        {submitLabel}
      </Button>
    </Form>
  )
}
