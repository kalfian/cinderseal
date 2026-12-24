import { PageHeading } from '../../components/heading'
import { PagedList } from '../../components/load-more'
import { ErrorNotice, LoadState } from '../../components/notice'
import { useI18n } from '../../i18n'
import { api, type AuditPageData } from '../../lib/api'
import { auditActionText } from './audit-text'
import { usePages } from '../../lib/hooks'

const append = (shown: AuditPageData, page: AuditPageData) => ({
  ...page,
  entries: [...shown.entries, ...page.entries],
})

export function AuditPage() {
  const i18n = useI18n()
  const { t, dateTime } = i18n
  const list = usePages(api.admin.audit, append)
  const { data, error, reload } = list
  return (
    <div className="grid gap-6">
      <PageHeading title={t('admin.audit')}>{t('audit.intro')}</PageHeading>
      {data ? <ErrorNotice error={error} /> : <LoadState error={error} retry={reload} />}
      {data?.entries.length === 0 && (
        <p className="rounded-sheet border border-dashed border-edge px-5 py-6 text-muted">{t('audit.empty')}</p>
      )}
      {data && (
        // A record of what happened, so it sits on the bare desk: who and when on one line, what below it.
        <PagedList list={list} count={data.entries.length} className="divide-y divide-line border-y border-line empty:hidden">
          {data.entries.map((entry) => (
            <li
              key={entry.id}
              className="grid grid-cols-[minmax(0,1fr)_auto] gap-x-6 gap-y-1 py-3 -outline-offset-2 md:grid-cols-[11rem_9rem_minmax(0,1fr)] md:items-baseline"
            >
              <time
                dateTime={entry.at}
                className="col-start-2 row-start-1 text-sm text-muted tabular-nums md:col-start-1"
              >
                {dateTime(entry.at)}
              </time>
              <strong className="col-start-1 row-start-1 font-semibold break-all md:col-start-2">
                {entry.actor === '(cli)' ? t('audit.cli') : entry.actor}
              </strong>
              <span className="col-span-2 min-w-0 break-words md:col-span-1 md:col-start-3 md:row-start-1">
                {auditActionText(entry.action, i18n)}
                {entry.target && (
                  <>
                    : <span className="font-semibold break-all">{entry.target}</span>
                  </>
                )}
                {entry.detail && <span className="block font-mono text-sm break-all text-muted">{entry.detail}</span>}
              </span>
            </li>
          ))}
        </PagedList>
      )}
    </div>
  )
}
