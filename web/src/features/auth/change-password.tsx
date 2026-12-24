import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button, ButtonLink } from '../../components/button'
import { PasswordField } from '../../components/field'
import { Form } from '../../components/form'
import { PageHeading } from '../../components/heading'
import { ErrorNotice, Notice } from '../../components/notice'
import { Sheet } from '../../components/sheet'
import { useI18n } from '../../i18n'
import { onlyErrors, passwordError } from '../../lib/account-rules'
import { api } from '../../lib/api'
import { useAction } from '../../lib/hooks'

export function ChangePasswordPage({ forced = false }: { forced?: boolean }) {
  const { t } = useI18n()
  const [saved, setSaved] = useState(false)
  return (
    <div className="grid max-w-md gap-6">
      {/* Saving removes the form and the focused button with it: the new key gives the focus to the heading. */}
      <PageHeading key={String(saved)} title={t(forced ? 'password.forced.title' : 'password.title')}>
        {t(forced ? 'password.forced.intro' : 'password.intro')}
      </PageHeading>
      {saved ? (
        <div className="grid justify-items-start gap-5">
          <Notice>{t('password.saved')}</Notice>
          <ButtonLink to="/">{t('notFound.back')}</ButtonLink>
        </div>
      ) : (
        <Sheet className="p-5 sm:p-7">
          <ChangePasswordForm forced={forced} onSuccess={() => setSaved(true)} />
        </Sheet>
      )}
    </div>
  )
}

/** Also shown inside other pages, where leaving would lose a link or a letter. */
export function ChangePasswordForm({
  forced,
  username,
  onSuccess,
}: {
  forced: boolean
  /** For an account that is not signed in on this page yet. */
  username?: string
  onSuccess: () => void
}) {
  const { t } = useI18n()
  const { user, signIn } = useSession()
  const [current, setCurrent] = useState('')
  const [next, setNext] = useState('')
  const [repeat, setRepeat] = useState('')
  const [errors, setErrors] = useState<ReturnType<typeof validate>>()
  const { busy, error, run } = useAction()

  function validate() {
    return onlyErrors({
      current: current ? undefined : t('invalid.required'),
      next: passwordError(next, t) ?? (next === current ? t('invalid.samePassword') : undefined),
      repeat: next === repeat ? undefined : t('invalid.repeat'),
    })
  }

  async function submit() {
    const found = validate()
    setErrors(found)
    if (found) return
    await run(async () => {
      const { user: updated } = await api.changePassword(
        { currentPassword: current, newPassword: next },
        username !== undefined,
      )
      signIn(updated)
      onSuccess()
    })
  }

  return (
    <Form errors={errors} onSubmit={submit}>
      <ErrorNotice error={error} />
      {/* Lets password managers store the new password under the right account. */}
      <input type="text" autoComplete="username" value={username ?? user?.username ?? ''} readOnly hidden />
      <PasswordField
        label={t(forced ? 'password.current.forced' : 'account.currentPassword')}
        value={current}
        onChange={(event) => setCurrent(event.target.value)}
        error={errors?.current}
        autoComplete="current-password"
      />
      <PasswordField
        label={t('account.newPassword')}
        hint={t('account.passwordHint')}
        value={next}
        onChange={(event) => setNext(event.target.value)}
        error={errors?.next}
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
        {t('password.submit')}
      </Button>
    </Form>
  )
}
