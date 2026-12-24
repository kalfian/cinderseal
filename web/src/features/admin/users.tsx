import { UserPlus } from 'lucide-react'
import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { PageHeading } from '../../components/heading'
import { ErrorNotice, LoadState } from '../../components/notice'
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
      <div className="flex flex-wrap items-end justify-between gap-4">
        {/* A deleted row takes the focus with it: the new key gives it back to the heading. */}
        <PageHeading key={data?.users.length} title={t('admin.users')} />
        <Button look="wax" onClick={() => setDialog('create')} className="max-sm:w-full">
          <UserPlus aria-hidden />
          {t('users.create')}
        </Button>
      </div>
      {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
      {data && (
        <ul>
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
  return (
    <li className="flex flex-wrap items-center gap-x-6 gap-y-3 border-t border-line py-4">
      <div className="min-w-0 flex-1 basis-64">
        <h2 className="flex flex-wrap items-center gap-2 text-base">
          <span className="break-all">{user.username}</span>
          {self && <span className="font-sans font-normal text-muted">({t('users.you')})</span>}
          {user.role === 'admin' && <Tag>{t('users.role.admin')}</Tag>}
          {user.disabled && <Tag strong>{t('users.disabled')}</Tag>}
        </h2>
        <p className="flex flex-wrap gap-x-4 text-sm text-muted tabular-nums">
          <span>{plural('users.activeSeals', user.activeSeals)}</span>
          <span>{size(user.usedBytes)}</span>
          <span>
            {user.lastLoginAt ? t('users.lastLogin', { time: dateTime(user.lastLoginAt) }) : t('users.neverLoggedIn')}
          </span>
        </p>
        {expiry && (
          <p className="text-sm text-muted">
            {Date.parse(expiry) > Date.now()
              ? t('users.temporary', { time: dateTime(expiry) })
              : t('users.temporaryExpired')}
          </p>
        )}
      </div>
      <Button onClick={onManage} aria-label={t('users.manage', { username: user.username })}>
        {t('users.manageShort')}
      </Button>
    </li>
  )
}
