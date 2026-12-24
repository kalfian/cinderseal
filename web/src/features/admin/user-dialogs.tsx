import { useState, type ReactNode } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { Choices } from '../../components/choices'
import { CopyButton } from '../../components/copy'
import { Dialog, DIALOG_ACTIONS } from '../../components/dialog'
import { TextField } from '../../components/field'
import { Form } from '../../components/form'
import { ErrorNotice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { normalizeUsername, usernameError } from '../../lib/account-rules'
import { api } from '../../lib/api'
import type { AdminUser, Role } from '../../lib/api-types'
import { useAction } from '../../lib/hooks'

interface Issued {
  username: string
  password: string
}

/** No onClose for the dialog itself: Escape must not throw away a password that is shown once. */
function TemporaryPassword({ issued, onClose }: { issued: Issued; onClose: () => void }) {
  const { t } = useI18n()
  return (
    <Dialog title={t('users.temp.title', { username: issued.username })}>
      <p>{t('users.temp.body')}</p>
      <div className="mt-4 flex flex-wrap items-center gap-3 rounded-base border border-line bg-field p-3">
        <code aria-label={t('users.temp.label')} className="min-w-0 flex-1 basis-40 font-mono break-all select-all">
          {issued.password}
        </code>
        <CopyButton text={issued.password} label={t('users.temp.copy')} />
      </div>
      <div className={DIALOG_ACTIONS}>
        <Button look="wax" onClick={onClose}>
          {t('action.done')}
        </Button>
      </div>
    </Dialog>
  )
}

export function CreateUserDialog({ onClose }: { onClose: () => void }) {
  const { t } = useI18n()
  const [username, setUsername] = useState('')
  const [role, setRole] = useState<Role>('user')
  const [errors, setErrors] = useState<{ username: string }>()
  const [issued, setIssued] = useState<Issued>()
  const { busy, error, run } = useAction()

  async function submit() {
    const problem = usernameError(username, t)
    setErrors(problem ? { username: problem } : undefined)
    if (problem) return
    await run(async () => {
      const { user, temporaryPassword } = await api.admin.createUser({ username: normalizeUsername(username), role })
      setIssued({ username: user.username, password: temporaryPassword })
    })
  }

  if (issued) return <TemporaryPassword key="issued" issued={issued} onClose={onClose} />
  return (
    <Dialog key="create" title={t('users.create.title')} onClose={onClose}>
      <Form errors={errors} onSubmit={submit}>
        <ErrorNotice error={error} />
        <TextField
          data-autofocus
          label={t('account.username')}
          hint={t('account.usernameHint')}
          value={username}
          onChange={(event) => setUsername(event.target.value)}
          error={errors?.username}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
        />
        <Choices
          legend={t('users.role')}
          value={role}
          onChange={setRole}
          options={[
            { value: 'user', label: t('users.role.user') },
            { value: 'admin', label: t('users.role.admin') },
          ]}
        />
        <div className={DIALOG_ACTIONS}>
          <Button onClick={onClose}>{t('action.cancel')}</Button>
          <Button type="submit" look="wax" busy={busy}>
            {t('users.create.submit')}
          </Button>
        </div>
      </Form>
    </Dialog>
  )
}

export function UserDialog({ user, onClose }: { user: AdminUser; onClose: () => void }) {
  const { t, plural } = useI18n()
  const session = useSession()
  const [deleting, setDeleting] = useState(false)
  const [issued, setIssued] = useState<Issued>()
  const { busy, error, run } = useAction()
  const self = session.user?.id === user.id

  async function change(action: () => Promise<unknown>) {
    if (!(await run(action))) return
    onClose()
    // Changing your own role changes what this session may see.
    if (self) void session.refresh()
  }

  if (issued) return <TemporaryPassword key="issued" issued={issued} onClose={onClose} />

  if (deleting) {
    return (
      <Dialog key="delete" title={t('users.delete.title', { username: user.username })} onClose={onClose}>
        <div className="grid gap-4">
          <p>
            {user.activeSeals === 0 ? t('users.delete.none') : plural('users.delete.body', user.activeSeals)}
          </p>
          <ErrorNotice error={error} />
        </div>
        <div className={DIALOG_ACTIONS}>
          <Button data-autofocus onClick={onClose}>
            {t('action.cancel')}
          </Button>
          <Button look="ember" busy={busy} onClick={() => change(() => api.admin.deleteUser(user.id))}>
            {t('users.delete')}
          </Button>
        </div>
      </Dialog>
    )
  }

  const nextRole = user.role === 'admin' ? 'user' : 'admin'
  return (
    <Dialog key="manage" title={t('users.manage', { username: user.username })} onClose={onClose}>
      <div className="grid gap-5">
        <ErrorNotice error={error} />
        <Button disabled={busy} onClick={() => change(() => api.admin.updateUser(user.id, { role: nextRole }))}>
          {t(nextRole === 'admin' ? 'users.makeAdmin' : 'users.makeUser')}
        </Button>
        {self ? (
          <p className="text-muted">{t('users.self')}</p>
        ) : (
          <>
            <Explained hint={t('users.rerollHint')}>
              <Button
                disabled={busy}
                onClick={() =>
                  run(async () => {
                    const { temporaryPassword } = await api.admin.rerollUser(user.id)
                    setIssued({ username: user.username, password: temporaryPassword })
                  })
                }
              >
                {t('users.reroll')}
              </Button>
            </Explained>
            <Explained hint={user.disabled ? undefined : t('users.disableHint')}>
              <Button
                disabled={busy}
                onClick={() => change(() => api.admin.updateUser(user.id, { disabled: !user.disabled }))}
              >
                {t(user.disabled ? 'users.enable' : 'users.disable')}
              </Button>
            </Explained>
            <Button look="ember" disabled={busy} onClick={() => setDeleting(true)}>
              {t('users.delete')}
            </Button>
          </>
        )}
      </div>
      <div className={DIALOG_ACTIONS}>
        <Button look="plain" onClick={onClose}>
          {t('action.close')}
        </Button>
      </div>
    </Dialog>
  )
}

function Explained({ hint, children }: { hint?: string; children: ReactNode }) {
  return (
    <div className="grid gap-1.5">
      {children}
      {hint && <p className="text-sm text-muted">{hint}</p>}
    </div>
  )
}
