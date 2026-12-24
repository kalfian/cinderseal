import { KeyRound, ShieldMinus, ShieldPlus, Trash2, UserCheck, UserX, type LucideIcon } from 'lucide-react'
import { useId, useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { Choices } from '../../components/choices'
import { ConfirmDialog, Dialog, DIALOG_ACTIONS } from '../../components/dialog'
import { TextField } from '../../components/field'
import { Form } from '../../components/form'
import { ErrorNotice, Notice } from '../../components/notice'
import { SecretValue } from '../../components/secret-value'
import { Tag } from '../../components/tag'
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
      <div className="grid gap-4">
        <Notice tone="ember">{t('users.temp.body')}</Notice>
        <SecretValue label={t('users.temp.label')} value={issued.password} copyLabel={t('users.temp.copy')} />
      </div>
      <div className={DIALOG_ACTIONS}>
        <Button onClick={onClose}>{t('action.done')}</Button>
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
            { value: 'user', label: t('users.role.user'), hint: t('users.role.userHint') },
            { value: 'admin', label: t('users.role.admin'), hint: t('users.role.adminHint') },
          ]}
        />
        <p className="text-sm text-muted">{t('users.create.note')}</p>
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
  const [asking, setAsking] = useState<'reroll' | 'delete'>()
  const [issued, setIssued] = useState<Issued>()
  const { busy, error, run } = useAction()
  const self = session.user?.id === user.id
  const dangerId = useId()

  async function change(action: () => Promise<unknown>) {
    if (!(await run(action))) return
    onClose()
    // Changing your own role changes what this session may see.
    if (self) void session.refresh()
  }

  if (issued) return <TemporaryPassword key="issued" issued={issued} onClose={onClose} />

  if (asking === 'reroll') {
    return (
      <ConfirmDialog
        key="reroll"
        title={t('users.reroll.title', { username: user.username })}
        body={t('users.reroll.body')}
        confirm={t('users.reroll.confirm')}
        onConfirm={async () => {
          const { temporaryPassword } = await api.admin.rerollUser(user.id)
          setIssued({ username: user.username, password: temporaryPassword })
        }}
        onClose={onClose}
      />
    )
  }
  if (asking === 'delete') {
    return (
      <ConfirmDialog
        key="delete"
        title={t('users.delete.title', { username: user.username })}
        body={user.activeSeals === 0 ? t('users.delete.none') : plural('users.delete.body', user.activeSeals)}
        confirm={t('users.delete')}
        onConfirm={async () => {
          await api.admin.deleteUser(user.id)
          onClose()
        }}
        onClose={onClose}
      />
    )
  }

  const nextRole = user.role === 'admin' ? 'user' : 'admin'
  return (
    <Dialog key="manage" title={t('users.manage', { username: user.username })} onClose={onClose}>
      <div className="grid gap-5">
        <p className="-mt-1 flex flex-wrap items-center gap-2 text-muted">
          <Tag>{t(`users.role.${user.role}`)}</Tag>
          {user.disabled && <Tag strong>{t('users.disabled')}</Tag>}
          <span className="text-sm tabular-nums">{plural('users.activeSeals', user.activeSeals)}</span>
        </p>
        <ErrorNotice error={error} />
        <div className="grid gap-2">
          <Action
            icon={nextRole === 'admin' ? ShieldPlus : ShieldMinus}
            title={t(nextRole === 'admin' ? 'users.makeAdmin' : 'users.makeUser')}
            hint={t(nextRole === 'admin' ? 'users.makeAdminHint' : 'users.makeUserHint')}
            disabled={busy}
            onClick={() => change(() => api.admin.updateUser(user.id, { role: nextRole }))}
          />
          {!self && (
            <>
              <Action
                icon={KeyRound}
                title={t('users.reroll')}
                hint={t('users.rerollHint')}
                disabled={busy}
                onClick={() => setAsking('reroll')}
              />
              <Action
                icon={user.disabled ? UserCheck : UserX}
                title={t(user.disabled ? 'users.enable' : 'users.disable')}
                hint={t(user.disabled ? 'users.enableHint' : 'users.disableHint')}
                disabled={busy}
                onClick={() => change(() => api.admin.updateUser(user.id, { disabled: !user.disabled }))}
              />
            </>
          )}
        </div>
        {self ? (
          <p className="border-t border-line pt-4 text-sm text-muted">{t('users.self')}</p>
        ) : (
          // What cannot be taken back stands apart, under its own name, and asks again before it happens.
          <section aria-labelledby={dangerId} className="grid gap-2 border-t border-line pt-4">
            <h3 id={dangerId} className="eyebrow">
              {t('users.danger')}
            </h3>
            <Action
              burns
              icon={Trash2}
              title={t('users.delete')}
              hint={t('users.deleteHint')}
              disabled={busy}
              onClick={() => setAsking('delete')}
            />
          </section>
        )}
      </div>
      <div className={DIALOG_ACTIONS}>
        <Button data-autofocus onClick={onClose}>
          {t('action.close')}
        </Button>
      </div>
    </Dialog>
  )
}

/** One thing that can be done to an account: what it is called, and what it will do, before it is pressed. */
function Action({
  icon: Icon,
  title,
  hint,
  burns = false,
  disabled,
  onClick,
}: {
  icon: LucideIcon
  title: string
  hint: string
  burns?: boolean
  disabled: boolean
  onClick: () => void
}) {
  const id = useId()
  // The button holds only its name and is stretched over the row, so the whole row can be pressed.
  return (
    <div
      className={
        'relative flex min-h-11 items-start gap-3 rounded-base border bg-field px-3.5 py-3 transition-colors duration-100 ' +
        'has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink ' +
        'has-[button:active]:translate-y-px has-disabled:opacity-55 ' +
        (burns
          ? 'border-ember has-[button:enabled:hover]:bg-ember-wash'
          : 'border-edge has-[button:enabled:hover]:border-ink has-[button:enabled:hover]:bg-paper')
      }
    >
      <Icon aria-hidden className={`mt-0.5 size-5 shrink-0 ${burns ? 'text-ember' : 'text-muted'}`} />
      <span className="grid min-w-0 gap-0.5">
        <button
          type="button"
          aria-describedby={`${id}-hint`}
          disabled={disabled}
          onClick={onClick}
          className="justify-self-start text-left font-semibold outline-none after:absolute after:inset-0 after:rounded-base disabled:cursor-not-allowed"
        >
          {title}
        </button>
        <span id={`${id}-hint`} className="text-sm text-muted">
          {hint}
        </span>
      </span>
    </div>
  )
}
