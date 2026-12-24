import { Info } from 'lucide-react'
import { CopyButton } from '../../components/copy'
import { useI18n } from '../../i18n'

/** Always a placeholder: a real token must not end up in a snippet people paste around. */
const TOKEN_PLACEHOLDER = 'cs_YOUR_TOKEN'

function mcpConfig(origin: string): string {
  const cinderseal = {
    command: 'cinderseal',
    args: ['mcp'],
    env: { CINDERSEAL_URL: origin, CINDERSEAL_TOKEN: TOKEN_PLACEHOLDER },
  }
  return JSON.stringify({ mcpServers: { cinderseal } }, null, 2)
}

export function McpGuide() {
  const { t } = useI18n()
  const config = mcpConfig(window.location.origin)
  return (
    <section aria-labelledby="mcp-title" className="grid gap-5">
      <div className="grid gap-2">
        <h2 id="mcp-title" className="border-b-2 border-ink pb-2 text-lg">
          {t('mcp.title')}
        </h2>
        <p className="max-w-[60ch] text-muted">{t('mcp.intro')}</p>
      </div>
      <div className="flex gap-2.5 rounded-base bg-wash px-4 py-3">
        <Info aria-hidden className="mt-0.5 size-5 shrink-0 text-wax-text" />
        <div className="grid gap-1">
          <h3 className="text-base">{t('mcp.privacy.title')}</h3>
          <p>{t('mcp.privacy.body')}</p>
          <p>{t('mcp.untrusted')}</p>
        </div>
      </div>
      <ol className="grid list-decimal gap-2 pl-6 marker:font-semibold">
        <li>{t('mcp.step.install', { command: 'cinderseal' })}</li>
        <li>{t('mcp.step.token')}</li>
        <li>{t('mcp.step.config')}</li>
      </ol>
      <div className="grid gap-3">
        <pre
          tabIndex={0}
          role="region"
          aria-label={t('mcp.config')}
          className="overflow-x-auto rounded-base bg-paper p-4 font-mono text-sm shadow-sheet"
        >
          {config}
        </pre>
        <div className="flex flex-wrap gap-2">
          <CopyButton text={config} label={t('mcp.copy')} />
        </div>
      </div>
      <p className="max-w-[60ch] text-sm text-muted">{t('mcp.files', { variable: 'CINDERSEAL_FILES_DIR' })}</p>
    </section>
  )
}
