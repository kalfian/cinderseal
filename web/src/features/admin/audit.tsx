import { PageHeading } from '../../components/heading'
import { ErrorNotice, LoadState } from '../../components/notice'
import { useI18n } from '../../i18n'
import { api } from '../../lib/api'
import { auditActionText } from './audit-text'
import { useLoad } from '../../lib/hooks'

export function AuditPage() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const { data, error, reload } = useLoad(api.admin.audit)
  return (
    <div className="grid gap-6">
      <PageHeading title={t('admin.audit')}>{t('audit.intro')}</PageHeading>
      {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
      {data?.entries.length === 0 && <p className="text-muted">{t('audit.empty')}</p>}
      {data && (
        <ol>
          {data.entries.map((entry) => (
            <li
              key={entry.id}
              className="grid gap-x-6 border-t border-line py-3 md:grid-cols-[11rem_9rem_minmax(0,1fr)] md:items-baseline"
            >
              <time dateTime={entry.at} className="text-sm text-muted tabular-nums">
                {dateTime(entry.at)}
              </time>
              <strong className="break-all">{entry.actor === '(cli)' ? t('audit.cli') : entry.actor}</strong>
              <span className="min-w-0 break-words">
                {auditActionText(entry.action, i18n)}
                {entry.target && (
                  <>
                    : <span className="font-semibold break-all">{entry.target}</span>
                  </>
                )}
                {entry.detail && <span className="text-muted"> ({entry.detail})</span>}
              </span>
            </li>
          ))}
        </ol>
      )}
    </div>
  )
}
