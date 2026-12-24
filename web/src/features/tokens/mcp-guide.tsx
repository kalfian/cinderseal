import { ArrowRight, ChevronRight, Info } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useSession } from '../../app/session'
import { TextLink } from '../../components/button'
import { CopyButton } from '../../components/copy'
import { CONTROL, Field } from '../../components/field'
import { PageHeading } from '../../components/heading'
import { Sheet } from '../../components/sheet'
import { useI18n } from '../../i18n'
import { publicOrigin } from '../../lib/public-origin'

/** Always a placeholder: a real token must not end up in a snippet people paste around. */
const TOKEN = 'cs_YOUR_TOKEN'
const PROGRAM = 'cinderseal'
const RELEASES = 'https://github.com/kalfian/cinderseal/releases'

/** The names and commands from docs/MCP.md and internal/mcpserver/guide.md. */
function snippets(origin: string) {
  return {
    install: `go install github.com/kalfian/cinderseal/cmd/cinderseal@latest`,
    login: `${PROGRAM} login ${origin}`,
    seal: `grep '^DB_PASSWORD=' .env | ${PROGRAM} seal`,
    open: `${PROGRAM} open --dir <directory> '<link>'`,
    remoteCommand: [
      `claude mcp add --transport http cinderseal-remote ${origin}/mcp \\`,
      `  --header "Authorization: Bearer ${TOKEN}"`,
    ].join('\n'),
    localCommand: `claude mcp add --scope user cinderseal -- ${PROGRAM} mcp`,
    localConfig: JSON.stringify({ mcpServers: { cinderseal: { command: PROGRAM, args: ['mcp'] } } }, null, 2),
  }
}

/**
 * What an agent is for here, then the four ways to connect one, easiest first. Holds nothing about the account,
 * so `page` makes it the whole public page, with a way to the tokens. Otherwise it is a part of the account page.
 */
export function McpGuide({ page = false }: { page?: boolean }) {
  const { t } = useI18n()
  const origin = publicOrigin(useSession().status.baseUrl)
  const text = snippets(origin)
  const Sub = page ? 'h2' : 'h3'
  const lead = (
    <div className="grid max-w-[60ch] gap-3">
      <p className="text-lg text-ink">{t('mcp.lead')}</p>
      <p className="text-muted">{t('mcp.needs')}</p>
      {page && (
        <TextLink to="/account/api" className="justify-self-start text-ink">
          {t('integrations.token')}
          <ArrowRight aria-hidden className="size-[1.125rem]" />
        </TextLink>
      )}
    </div>
  )
  return (
    <section aria-labelledby={page ? undefined : 'mcp-title'} className="grid gap-8">
      {page ? (
        <PageHeading title={t('integrations.title')}>{lead}</PageHeading>
      ) : (
        <div className="grid gap-3">
          <h2 id="mcp-title" className="display text-xl">
            {t('mcp.title')}
          </h2>
          {lead}
        </div>
      )}
      <ol className="grid border-b border-line">
        <Way as={Sub} step={1} title={t('mcp.way.prompt')} when={t('mcp.way.promptWhen')}>
          <AgentPrompt prompt={agentPrompt(origin)} />
        </Way>
        <Way as={Sub} step={2} title={t('mcp.shell.title')} when={t('mcp.shell.when')}>
          <p>{t('mcp.shell.body', { command: PROGRAM })}</p>
          <Snippet caption={t('mcp.shell.login')} name={t('mcp.shell.copyLogin')} text={text.login} />
          <p>{t('mcp.shell.loginWhy')}</p>
          <Snippet caption={t('mcp.shell.seal')} name={t('mcp.shell.copySeal')} text={text.seal} />
          <p>{t('mcp.shell.sealResult')}</p>
          <Snippet caption={t('mcp.shell.open')} name={t('mcp.shell.copyOpen')} text={text.open} />
          <p>{t('mcp.shell.openResult')}</p>
          <details className="group">
            <summary className="flex min-h-11 w-fit list-none items-center gap-1.5 rounded-base font-semibold underline decoration-edge underline-offset-4 hover:decoration-ink [&::-webkit-details-marker]:hidden">
              <ChevronRight aria-hidden className="size-[1.125rem] shrink-0 text-muted group-open:rotate-90" />
              {t('mcp.install', { command: PROGRAM })}
            </summary>
            <div className="grid gap-3 pt-2 [&>p]:max-w-[60ch]">
              <Snippet caption={t('mcp.install.go')} name={t('mcp.install.copy')} text={text.install} />
              <p>
                {t('mcp.install.download', { command: PROGRAM })}{' '}
                <a
                  href={RELEASES}
                  target="_blank"
                  rel="noreferrer"
                  className="font-mono text-sm break-all underline decoration-edge underline-offset-4 hover:decoration-ink"
                >
                  {RELEASES.replace('https://', '')}
                </a>
              </p>
            </div>
          </details>
        </Way>
        <Way as={Sub} step={3} title={t('mcp.local.title')} when={t('mcp.local.when')}>
          <p>{t('mcp.local.can')}</p>
          <p>{t('mcp.local.content')}</p>
          <p>{t('mcp.local.install', { command: PROGRAM })}</p>
          <p>{t('mcp.local.login', { command: `${PROGRAM} login` })}</p>
          <Snippet
            caption={t('mcp.command')}
            label={t('mcp.local.commandLabel')}
            name={t('mcp.local.copy')}
            text={text.localCommand}
          />
          <Snippet caption={t('mcp.others')} label={t('mcp.config')} name={t('mcp.copy')} text={text.localConfig} />
          <p>{t('mcp.files', { folder: '~/received', variable: 'CINDERSEAL_FILES_DIR' })}</p>
        </Way>
        <Way as={Sub} step={4} title={t('mcp.remote.title')} when={t('mcp.remote.when')}>
          <p>{t('mcp.remote.can')}</p>
          <p>{t('mcp.remote.cannot')}</p>
          <Snippet
            caption={t('mcp.command')}
            label={t('mcp.remote.commandLabel')}
            name={t('mcp.remote.copy')}
            text={text.remoteCommand}
          />
          <p className="text-sm text-muted">{t('mcp.remote.client', { token: TOKEN })}</p>
        </Way>
      </ol>
      <section aria-labelledby="mcp-privacy" className="flex gap-3 rounded-base bg-flap px-4 py-4 shadow-[inset_0_0_0_1px_var(--line)] sm:px-5">
        <Info aria-hidden className="mt-0.5 size-5 shrink-0 text-muted" />
        <div className="grid min-w-0 gap-2">
          <Sub id="mcp-privacy" className="text-base">
            {t('mcp.privacy.title')}
          </Sub>
          <ul className="grid max-w-[68ch] list-disc gap-1.5 pl-5 marker:text-edge">
            <li>{t('mcp.privacy.body')}</li>
            <li>{t('mcp.privacy.window')}</li>
            <li>{t('mcp.privacy.limits')}</li>
            <li>{t('mcp.untrusted')}</li>
          </ul>
        </div>
      </section>
    </section>
  )
}

/** One way to connect: its place in the order, what it is called and when to take it, then how. */
function Way({
  as: Heading,
  step,
  title,
  when,
  children,
}: {
  as: 'h2' | 'h3'
  step: number
  title: string
  when: string
  children: ReactNode
}) {
  const id = useId()
  return (
    <li className="border-t border-line py-7 sm:py-8">
      <section aria-labelledby={id} className="grid gap-x-10 gap-y-4 md:grid-cols-[16rem_minmax(0,1fr)]">
        <div className="grid grid-cols-[auto_minmax(0,1fr)] content-start gap-x-3 gap-y-0.5">
          <span
            aria-hidden="true"
            className="row-span-2 grid size-8 place-items-center self-start rounded-full bg-ink text-sm font-bold text-paper tabular-nums"
          >
            {step}
          </span>
          <Heading id={id} className="pt-0.5 text-lg">
            {title}
          </Heading>
          <p className="text-sm text-muted">{when}</p>
        </div>
        <div className="grid content-start gap-3 [&>p]:max-w-[60ch]">{children}</div>
      </section>
    </li>
  )
}

/** Always English, like the page it names, so that it works the same in every agent. */
function agentPrompt(origin: string) {
  return (
    `Set up CinderSeal on this computer by following ${origin}/llms.txt. ` +
    'Check every step first and do only what is missing: install the cinderseal program, connect its MCP server to yourself, and check whether I am signed in. ' +
    'If I am not, give me the one command to run in my own terminal. ' +
    'Never ask me for the API token, and never write a secret into our chat. ' +
    'At the end, tell me what was already there, what you changed and what is left for me.'
  )
}

/** The shortest way in: agents read the plain text at the address in the prompt, because they do not run this page. */
function AgentPrompt({ prompt }: { prompt: string }) {
  const { t } = useI18n()
  return (
    <Sheet className="grid gap-4 p-5 sm:p-6">
      <Field label={t('mcp.prompt')} hint={t('mcp.promptHint')}>
        {(control) => (
          <textarea
            {...control}
            lang="en"
            rows={7}
            value={prompt}
            readOnly
            onFocus={(event) => event.target.select()}
            className={`${CONTROL} field-sizing-content resize-none`}
          />
        )}
      </Field>
      <div className="flex flex-wrap gap-2">
        <CopyButton text={prompt} label={t('mcp.copyPrompt')} look="wax" className="max-sm:w-full" />
      </div>
    </Sheet>
  )
}

/** Something to paste into a terminal or a file: what it is, the button that copies it, and the text. */
function Snippet({
  caption,
  label = caption,
  name,
  text,
}: {
  caption: string
  /** Names the text itself, when the caption is shared with another snippet. */
  label?: string
  /** Names the copy button. */
  name: string
  text: string
}) {
  const { t } = useI18n()
  return (
    <figure className="grid rounded-base bg-field shadow-[inset_0_0_0_1px_var(--line)]">
      <figcaption className="flex flex-wrap items-center justify-between gap-x-3 border-b border-line py-1 pr-1 pl-4">
        <span className="eyebrow">{caption}</span>
        <CopyButton text={text} label={t('action.copy')} name={name} />
      </figcaption>
      <pre
        tabIndex={0}
        role="group"
        aria-label={label}
        className="overflow-x-auto rounded-b-base px-4 py-3.5 font-mono text-sm leading-6 -outline-offset-2"
      >
        {text}
      </pre>
    </figure>
  )
}
