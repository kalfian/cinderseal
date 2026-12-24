import { Hourglass, UserPlus } from 'lucide-react'
import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { PageHeading } from '../../components/heading'
import { Initial } from '../../components/initial'
import { ErrorNotice, LoadState } from '../../components/notice'
import { SHEET } from '../../components/sheet'
import { Tag } from '../../components/tag'
import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import type { AdminUser } from '../../lib/api-types'
import { useLoad } from '../../lib/hooks'
import { CreateUserDialog, UserDialog } from './user-dialogs'

export function UsersPage() {
  const { t } = useI18n()
  const { data, error, reload } = useLoad(api.admin.users)
  const [dialog, setDialog] = useState<'create' | AdminUser>()
  function close() {
    setDialog(undefined)
    reload()
  }
  return (
    <div className="grid gap-6">
      <div className="flex flex-wrap items-end justify-between gap-x-10 gap-y-5">
        {/* A deleted row takes the focus with it: the new key gives it back to the heading. */}
        <PageHeading key={data?.users.length} title={t('admin.users')}>
          {t('users.intro')}
        </PageHeading>
        {/* Wax is kept for the dialog, where the account is really made. */}
        <Button onClick={() => setDialog('create')} className="max-sm:w-full">
          <UserPlus aria-hidden />
          {t('users.create')}
        </Button>
      </div>
      {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
      {data && (
        <ul className={`${SHEET} divide-y divide-line`}>
          {data.users.map((user) => (
            <UserRow key={user.id} user={user} onManage={() => setDialog(user)} />
          ))}
        </ul>
      )}
      {dialog === 'create' && <CreateUserDialog onClose={close} />}
      {typeof dialog === 'object' && <UserDialog user={dialog} onClose={close} />}
    </div>
  )
}

function UserRow({ user, onManage }: { user: AdminUser; onManage: () => void }) {
  const { t, plural, size, dateTime } = useI18n()
  const self = useSession().user?.id === user.id
  const expiry = user.temporaryPasswordExpiresAt
  // Read once: a row does not need to flip the moment the password runs out.
  const [expired] = useState(() => Boolean(expiry) && Date.parse(expiry!) <= Date.now())
  return (
    <li className="grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-4 gap-y-3 px-4 py-4 sm:grid-cols-[auto_minmax(0,1fr)_auto] sm:px-6">
      <Initial username={user.username} quiet={user.disabled} />
      <div className="grid min-w-0 gap-0.5">
        <h2 className="flex flex-wrap items-center gap-x-2 gap-y-1 text-base">
          <span className={`break-all ${user.disabled ? 'text-muted' : ''}`}>{user.username}</span>
          {self && <span className="font-sans font-normal text-muted">({t('users.you')})</span>}
          {user.role === 'admin' && <Tag>{t('users.role.admin')}</Tag>}
          {user.disabled && <Tag strong>{t('users.disabled')}</Tag>}
        </h2>
        <p className="flex flex-wrap gap-x-4 gap-y-0.5 text-sm text-muted tabular-nums">
          <span>{plural('users.activeSeals', user.activeSeals)}</span>
          <span>{size(user.usedBytes)}</span>
          <span>
            {user.lastLoginAt ? t('users.lastLogin', { time: dateTime(user.lastLoginAt) }) : t('users.neverLoggedIn')}
          </span>
        </p>
        {expiry && (
          // A password that runs out is time burning down, so it is written in ember until it is gone.
          <p className={`flex gap-1.5 text-sm font-semibold ${expired ? 'text-wax-text' : 'text-ember-text'}`}>
            <Hourglass aria-hidden className="mt-0.5 size-4 shrink-0" />
            <span>{expired ? t('users.temporaryExpired') : t('users.temporary', { time: dateTime(expiry) })}</span>
          </p>
        )}
      </div>
      <Button
        onClick={onManage}
        aria-label={t('users.manage', { username: user.username })}
        className="col-start-2 justify-self-start sm:col-start-3"
      >
        {t('users.manageShort')}
      </Button>
    </li>
  )
}
