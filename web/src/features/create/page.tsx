import { Flame, Stamp } from 'lucide-react'
import { useState } from 'react'
import { useSession } from '../../app/session'
import { Button } from '../../components/button'
import { Dialog } from '../../components/dialog'
import { TextField } from '../../components/field'
import { Form } from '../../components/form'
import { PageHeading, SectionHeading } from '../../components/heading'
import { InsecureContext } from '../../components/insecure'
import { LeaveGuard } from '../../components/leave-guard'
import { WorkProgress } from '../../components/meter'
import { ErrorNotice } from '../../components/notice'
import { useI18n } from '../../i18n'
import { passwordError } from '../../lib/account-rules'
import { api } from '../../lib/api'
import type { Access } from '../../lib/api-types'
import { encryptSeal, generatePassword } from '../../lib/crypto'
import { hasCode } from '../../lib/errors'
import { useAction } from '../../lib/hooks'
import { publicOrigin } from '../../lib/public-origin'
import { draftProblems, expirySeconds, viewLimit, type Draft } from '../../lib/seal-rules'
import { ChangePasswordForm } from '../auth/change-password'
import { LoginForm } from '../auth/login-form'
import { AccessChoices } from '../seals/access-choices'
import { ExpiryChoice, ViewsChoice } from './burn-rules'
import { Letter } from './letter'
import { PasswordChoice, type PasswordSource } from './password-choice'
import { Result, type SealedResult } from './result'

export function CreatePage() {
  const [result, setResult] = useState<SealedResult>()
  if (!window.isSecureContext) return <InsecureContext />
  return result ? <Result {...result} /> : <CreateForm onSealed={setResult} />
}

function CreateForm({ onSealed }: { onSealed: (result: SealedResult) => void }) {
  const { t, plural, size, duration } = useI18n()
  const { limits, baseUrl } = useSession().status
  const [draft, setDraft] = useState<Draft>({
    text: '',
    files: [],
    label: '',
    expiry: String(limits.defaultExpirySeconds),
    expiryAmount: '3',
    expiryUnit: 'days',
    views: 'none',
    viewsAmount: '5',
  })
  const [access, setAccess] = useState<Access>('login')
  const [password, setPassword] = useState<{ source: PasswordSource; value: string }>(() => ({
    source: 'auto',
    value: generatePassword(),
  }))
  const [errors, setErrors] = useState<ReturnType<typeof validate>>()
  const [upload, setUpload] = useState<number>()
  const [account, setAccount] = useState<AccountStep>()
  const { busy, error, run } = useAction()
  const change = (part: Partial<Draft>) => setDraft((current) => ({ ...current, ...part }))

  function validate() {
    const problems = draftProblems(draft, limits)
    const weak = passwordError(password.value, t)
    if (problems.size === 0 && !weak) return undefined
    return {
      content: problems.has('empty')
        ? t('create.empty')
        : problems.has('tooBig')
          ? t('create.tooBig', { max: size(limits.maxSealBytes) })
          : undefined,
      label: problems.has('label') ? t('invalid.label') : undefined,
      expiry: problems.has('expiry') ? t('invalid.expiry', { max: duration(limits.maxExpirySeconds) }) : undefined,
      views: problems.has('views') ? t('invalid.number', { min: 1, max: limits.maxViews }) : undefined,
      password: weak,
    }
  }

  // After a failed attempt the messages follow the draft, so each one goes away once it is fixed.
  const shown = errors && validate()

  async function seal() {
    const found = validate()
    setErrors(found)
    if (found) return
    const expiresInSeconds = expirySeconds(draft, limits)!
    const maxViews = viewLimit(draft, limits) as number | null
    setUpload(undefined)
    await run(async () => {
      const { linkKey, blob, salt, linkProofHash, openTokenHash } = await encryptSeal(
        { text: draft.text, files: draft.files },
        password.value,
      )
      setUpload(0)
      const meta = {
        cryptoVersion: 1 as const,
        label: draft.label.trim(),
        access,
        maxViews,
        expiresInSeconds,
        salt,
        linkProofHash,
        openTokenHash,
      }
      try {
        const created = await api.createSeal(meta, blob, setUpload)
        onSealed({
          link: `${publicOrigin(baseUrl)}/s/${created.seal.id}#${linkKey}`,
          // Whoever typed it knows it. It can be a personal password, which nobody else should see.
          password: password.source === 'auto' ? password.value : null,
          expiresInSeconds,
          maxViews,
        })
      } catch (cause) {
        if (hasCode(cause, 'unauthorized')) setAccount({ step: 'login' })
        if (hasCode(cause, 'password_change_required')) setAccount({ step: 'password' })
        throw cause
      }
    })
  }

  const seconds = expirySeconds(draft, limits)
  const views = viewLimit(draft, limits)

  return (
    <div className="grid gap-8">
      <PageHeading title={t('create.title')}>{t('create.intro')}</PageHeading>
      <Form errors={errors} onSubmit={seal} className="gap-8">
        <fieldset disabled={busy} className="grid min-w-0 gap-10 md:grid-cols-[minmax(0,7fr)_minmax(0,5fr)] md:gap-12">
          <div className="min-w-0 md:sticky md:top-6 md:self-start">
            <Letter
              text={draft.text}
              files={draft.files}
              limits={limits}
              error={shown?.content}
              onText={(text) => change({ text })}
              onFiles={(files) => change({ files })}
            />
          </div>
          <div className="grid min-w-0 content-start gap-7">
            <SectionHeading>{t('create.rules')}</SectionHeading>
            <ExpiryChoice draft={draft} limits={limits} error={shown?.expiry} onChange={change} />
            <ViewsChoice draft={draft} error={shown?.views} onChange={change} />
            <AccessChoices value={access} onChange={setAccess} />
            <PasswordChoice
              source={password.source}
              password={password.value}
              error={shown?.password}
              onChange={(source, value) => setPassword({ source, value })}
            />
            <TextField
              label={
                <>
                  {t('create.label')} <span className="font-normal text-muted">({t('create.optional')})</span>
                </>
              }
              hint={t('create.labelHint')}
              value={draft.label}
              onChange={(event) => change({ label: event.target.value })}
              error={shown?.label}
              autoComplete="off"
            />
          </div>
        </fieldset>
        {/* Stays in reach on a long form, and says in one line what pressing it will do. */}
        <div className="sticky bottom-0 z-10 -mx-4 grid items-center gap-x-8 gap-y-3 border-t border-line bg-ash px-4 py-3 sm:-mx-6 sm:grid-cols-[minmax(0,1fr)_auto] sm:px-6 sm:py-4">
          <div className="grid min-w-0 content-center">
            {busy ? (
              <WorkProgress label={t(upload === undefined ? 'create.encrypting' : 'create.uploading')} value={upload} />
            ) : error && !account ? (
              <ErrorNotice error={error} />
            ) : (
              seconds !== undefined &&
              views !== undefined && (
                <p className="flex items-start gap-2 text-sm text-muted">
                  <Flame aria-hidden className="mt-0.5 size-4 shrink-0 text-ember" />
                  <span>
                    {views === null
                      ? t('result.burns', { time: duration(seconds) })
                      : plural('result.burnsViews', views, { time: duration(seconds) })}{' '}
                    <span className="max-sm:hidden">{t(`seal.access.${access}`)}.</span>
                  </span>
                </p>
              )
            )}
          </div>
          <Button type="submit" look="wax" size="lg" busy={busy} className="sm:min-w-64">
            <Stamp aria-hidden />
            {t('create.submit')}
          </Button>
        </div>
      </Form>
      {(busy || draft.text || draft.files.length > 0 || draft.label) && (
        <LeaveGuard
          title={t(busy ? 'create.leave.title' : 'create.discard.title')}
          body={t(busy ? 'create.leave.body' : 'create.discard.body')}
          stay={t('result.leave.stay')}
          leave={t('result.leave.go')}
        />
      )}
      {account && <AccountDialog account={account} onChange={setAccount} />}
    </div>
  )
}

type AccountStep = { step: 'login' } | { step: 'password'; username?: string }

/** Gets a working session back without leaving the page, so the letter survives. */
function AccountDialog({
  account,
  onChange,
}: {
  account: AccountStep
  onChange: (account: AccountStep | undefined) => void
}) {
  const { t } = useI18n()
  const close = () => onChange(undefined)
  if (account.step === 'password') {
    return (
      <Dialog key="password" title={t('password.forced.title')} onClose={close}>
        <p className="mb-5 text-muted">{t('create.password.forced')}</p>
        <ChangePasswordForm forced username={account.username} onSuccess={close} />
      </Dialog>
    )
  }
  return (
    <Dialog key="login" title={t('create.login.title')} onClose={close}>
      <p className="mb-5 text-muted">{t('create.login.body')}</p>
      <LoginForm
        onSuccess={close}
        onTemporaryPassword={({ username }) => onChange({ step: 'password', username })}
      />
    </Dialog>
  )
}
