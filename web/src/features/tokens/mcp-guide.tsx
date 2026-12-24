import { Info } from 'lucide-react'
import { useId, type ReactNode } from 'react'
import { useSession } from '../../app/session'
import { CopyButton } from '../../components/copy'
import { TextField } from '../../components/field'
import { useI18n } from '../../i18n'
import { publicOrigin } from '../../lib/public-origin'

/** Always a placeholder: a real token must not end up in a snippet people paste around. */
const TOKEN = 'cs_YOUR_TOKEN'

/** The names and commands from docs/MCP.md. */
function snippets(origin: string) {
  const local = {
    command: 'cinderseal',
    args: ['mcp'],
    env: { CINDERSEAL_URL: origin, CINDERSEAL_TOKEN: TOKEN },
  }
  return {
    remoteCommand: [
      `claude mcp add --transport http cinderseal ${origin}/mcp \\`,
      `  --header "Authorization: Bearer ${TOKEN}"`,
    ].join('\n'),
    localCommand: [
      'claude mcp add cinderseal-local \\',
      `  -e CINDERSEAL_URL=${origin} -e CINDERSEAL_TOKEN=${TOKEN} \\`,
      '  -- cinderseal mcp',
    ].join('\n'),
    localConfig: JSON.stringify({ mcpServers: { 'cinderseal-local': local } }, null, 2),
  }
}

/** Holds nothing about the account, so it also stands on the public page. */
export function McpGuide() {
  const { t } = useI18n()
  const { remoteCommand, localCommand, localConfig } = snippets(publicOrigin(useSession().status.baseUrl))
  return (
    <section aria-labelledby="mcp-title" className="grid gap-8">
      <div className="grid gap-5">
        <div className="grid gap-2">
          <h2 id="mcp-title" className="border-b-2 border-ink pb-2 text-lg">
            {t('mcp.title')}
          </h2>
        </div>
        <AgentAddress />
        <div className="grid gap-2">
          <h3 className="text-lg">{t('mcp.manual')}</h3>
          <p className="max-w-[60ch] text-muted">{t('mcp.intro', { token: TOKEN })}</p>
        </div>
        <div className="flex gap-2.5 rounded-base bg-wash px-4 py-3">
          <Info aria-hidden className="mt-0.5 size-5 shrink-0 text-wax-text" />
          <div className="grid gap-1">
            <h3 className="text-base">{t('mcp.privacy.title')}</h3>
            <p>{t('mcp.privacy.body')}</p>
            <p>{t('mcp.untrusted')}</p>
          </div>
        </div>
      </div>
      <Server title={t('mcp.remote.title')}>
        <p>{t('mcp.remote.can')}</p>
        <p>{t('mcp.remote.cannot')}</p>
        <Snippet
          caption={t('mcp.command')}
          label={t('mcp.remote.commandLabel')}
          text={remoteCommand}
          copyLabel={t('mcp.remote.copy')}
        />
        <p className="text-sm text-muted">{t('mcp.remote.client')}</p>
      </Server>
      <Server title={t('mcp.local.title')}>
        <p>{t('mcp.local.can')}</p>
        <p>{t('mcp.local.install', { command: 'cinderseal' })}</p>
        <Snippet
          caption={t('mcp.command')}
          label={t('mcp.local.commandLabel')}
          text={localCommand}
          copyLabel={t('mcp.local.copy')}
        />
        <Snippet caption={t('mcp.others')} label={t('mcp.config')} text={localConfig} copyLabel={t('mcp.copy')} />
        <p className="text-sm text-muted">{t('mcp.files', { variable: 'CINDERSEAL_FILES_DIR' })}</p>
      </Server>
    </section>
  )
}

/** The shortest way in: agents read the plain text there, because they do not run this page. */
function AgentAddress() {
  const { t } = useI18n()
  const address = `${publicOrigin(useSession().status.baseUrl)}/llms.txt`
  return (
    <div className="grid gap-3 rounded-base bg-paper p-4 shadow-sheet sm:p-6">
      <TextField
        label={t('mcp.address')}
        hint={t('mcp.addressHint', { token: TOKEN })}
        value={address}
        readOnly
        onFocus={(event) => event.target.select()}
        className="font-mono"
      />
      <div className="flex flex-wrap gap-2">
        <CopyButton text={address} label={t('mcp.copyAddress')} look="wax" className="max-sm:w-full" />
      </div>
    </div>
  )
}

function Server({ title, children }: { title: string; children: ReactNode }) {
  const id = useId()
  return (
    <section
      aria-labelledby={id}
      className="grid gap-4 border-t border-line pt-6 md:grid-cols-[14rem_minmax(0,1fr)] md:gap-8"
    >
      <h3 id={id} className="text-lg">
        {title}
      </h3>
      <div className="grid gap-3 [&>p]:max-w-[60ch]">{children}</div>
    </section>
  )
}

function Snippet({
  caption,
  label,
  text,
  copyLabel,
}: {
  caption: string
  label: string
  text: string
  copyLabel: string
}) {
  return (
    <div className="mt-2 grid gap-2">
      <p className="font-semibold">{caption}</p>
      <pre
        tabIndex={0}
        role="region"
        aria-label={label}
        className="overflow-x-auto rounded-base bg-paper p-4 font-mono text-sm shadow-sheet"
      >
        {text}
      </pre>
      <div className="flex flex-wrap gap-2">
        <CopyButton text={text} label={copyLabel} />
      </div>
    </div>
  )
}
