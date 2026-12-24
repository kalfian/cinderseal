import { useEffect } from 'react'
import { useLocation, useParams } from 'react-router'
import { Button } from '../../components/button'
import { PageHeading } from '../../components/heading'
import { InsecureContext } from '../../components/insecure'
import { WorkProgress } from '../../components/meter'
import { ErrorNotice, LoadState, Loading } from '../../components/notice'
import { useI18n } from '../../i18n'
import { needsLogin } from '../../lib/errors'
import { splitFragment } from '../../lib/one-link'
import { Contents } from './contents'
import { Envelope } from './envelope'
import type { OpenState } from './machine'
import { CENTER, InlineLogin, Locked, Resume, Sealed } from './sealed'
import { useOpenSeal } from './use-open-seal'

export function OpenPage() {
  const { id = '' } = useParams()
  const { linkKey, password } = splitFragment(useLocation().hash.slice(1))
  if (!window.isSecureContext) return <InsecureContext />
  // Another link pasted into the same tab starts over.
  return <OpenSeal key={`${id}#${linkKey}.${password}`} id={id} linkKey={linkKey} password={password} />
}

function OpenSeal({ id, linkKey, password }: { id: string; linkKey: string; password?: string }) {
  const seal = useOpenSeal(id, linkKey)
  const { state } = seal
  const opened = state.step === 'opened'
  useEffect(() => {
    // The password has done its work. The router is left out, because a new location would close the opened seal.
    if (opened && password) window.history.replaceState(window.history.state, '', `${window.location.pathname}#${linkKey}`)
  }, [opened, password, linkKey])
  if (state.step === 'opened') return <Contents content={state.content} lastView={state.lastView} />
  return (
    <Envelope state={GONE.includes(state.step) ? 'gone' : 'sealed'}>
      <Step state={state} seal={seal} linkPassword={password} />
    </Envelope>
  )
}

/** Steps where there is no seal left to break, so the envelope shows ash instead of wax. */
const GONE: OpenState['step'][] = ['unavailable', 'bad_link', 'unsupported', 'damaged']

function Step({
  state,
  seal,
  linkPassword,
}: {
  state: Exclude<OpenState, { step: 'opened' }>
  seal: ReturnType<typeof useOpenSeal>
  linkPassword?: string
}) {
  const { t } = useI18n()
  switch (state.step) {
    case 'loading':
      return <Loading>{t('open.loading')}</Loading>
    case 'bad_link':
      return <PageHeading className={CENTER} title={t('open.badLink.title')}>{t('open.badLink.body')}</PageHeading>
    case 'unavailable':
      return <PageHeading className={CENTER} title={t('open.unavailable.title')}>{t('open.unavailable.body')}</PageHeading>
    case 'unsupported':
      return <PageHeading className={CENTER} title={t('open.version.title')}>{t('open.version.body')}</PageHeading>
    case 'damaged':
      return <PageHeading className={CENTER} title={t('open.damaged.title')}>{t('open.damaged.body')}</PageHeading>
    case 'load_failed':
      return (
        <>
          <PageHeading className={CENTER} title={t('open.failed.title')} />
          <LoadState error={state.error} retry={seal.load} />
        </>
      )
    case 'sealed':
      return (
        <Sealed
          info={state.info}
          refusal={state.refusal}
          // Only honoured for the last view, as in docs/CRYPTO.md.
          linkPassword={state.info.viewsRemaining === 1 ? linkPassword : undefined}
          onUnlock={(password) => void seal.unlock(state.info, password)}
          onSignedIn={() => void seal.loadInfo()}
        />
      )
    case 'locked':
      return <Locked until={state.until} onEnd={seal.load} />
    case 'resume':
      return (
        <Resume
          ticket={state.ticket}
          wrong={state.wrong}
          linkPassword={state.ticket.lastView ? linkPassword : undefined}
          error={state.error}
          onSubmit={(password) => void seal.resume(state.ticket, password)}
        />
      )
    case 'working':
      return <Working phase={state.phase} progress={state.progress} />
    case 'interrupted': {
      const retry = () => void seal.resumeGrant(state.grant)
      const { confirmed } = state.grant.ticket
      return (
        <div className="grid justify-items-center gap-5">
          <PageHeading className={CENTER} title={t(confirmed ? 'open.interrupted.title' : 'open.unconfirmed.title')}>
            {t(confirmed ? 'open.interrupted.body' : 'open.unconfirmed.body')}
          </PageHeading>
          {needsLogin(state.error) ? (
            <div className="w-full">
              <InlineLogin onSignedIn={retry} />
            </div>
          ) : (
            <>
              <ErrorNotice error={state.error} />
              <Button look="wax" onClick={retry}>
                {t(confirmed ? 'open.interrupted.retry' : 'app.retry')}
              </Button>
            </>
          )}
        </div>
      )
    }
  }
}

const PHASES = { keys: 'open.keys', retry: 'open.retrying', download: 'open.downloading', decrypt: 'open.decrypting' } as const

function Working({ phase, progress }: { phase: keyof typeof PHASES; progress?: number }) {
  const { t } = useI18n()
  return (
    <div className="grid gap-6">
      <PageHeading className={CENTER} title={t('open.working.title')} />
      <WorkProgress label={t(PHASES[phase])} value={progress} />
    </div>
  )
}
