import { Download, FileText } from 'lucide-react'
import { Button } from '../../components/button'
import { CopyButton } from '../../components/copy'
import { PageHeading } from '../../components/heading'
import { Notice } from '../../components/notice'
import { useI18n } from '../../i18n'
import type { SealContent } from '../../lib/crypto'
import { safeFileName } from '../../lib/format'
import { saveFile } from '../../lib/save-file'
import { Envelope } from './envelope'

const INSET = 'rounded-base bg-field shadow-[inset_0_0_0_1px_var(--line)]'

/** Text can be copied and files saved. Nothing is previewed. */
export function Contents({ content, lastView }: { content: SealContent; lastView: boolean }) {
  const { t, plural, size } = useI18n()
  return (
    <Envelope state="broken">
      <div className="grid gap-7">
        <PageHeading title={t('open.done.title')}>{t('open.done.body')}</PageHeading>
        {lastView && <Notice tone="ember">{t('open.lastView')}</Notice>}
        {content.text && (
          <section aria-label={t('open.text')} className={`grid ${INSET}`}>
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line py-2 pr-2 pl-4">
              <p aria-hidden="true" className="eyebrow">
                {t('open.text')}
              </p>
              <CopyButton text={content.text} label={t('open.copyText')} />
            </div>
            <pre translate="no" tabIndex={0} className="max-h-[60vh] overflow-auto rounded-b-base p-4 font-mono text-sm leading-6 break-words whitespace-pre-wrap -outline-offset-2">
              {content.text}
            </pre>
          </section>
        )}
        {content.files.length > 0 && (
          <section className="grid gap-3">
            <div>
              <h2 className="text-lg">{plural('open.files', content.files.length)}</h2>
              <p className="text-sm text-muted">{t('open.filesHint')}</p>
            </div>
            <ul className={`divide-y divide-line ${INSET}`}>
              {content.files.map((file, index) => (
                <li key={index} className="flex items-center gap-3 py-2 pr-2 pl-4">
                  <FileText aria-hidden className="size-5 shrink-0 text-muted" />
                  <span className="min-w-0 flex-1">
                    <bdi translate="no" className="block font-semibold break-all">{safeFileName(file.name)}</bdi>
                    <span className="text-sm text-muted tabular-nums">{size(file.size)}</span>
                  </span>
                  <Button
                    aria-label={t('open.download', { name: safeFileName(file.name) })}
                    onClick={() => saveFile(file)}
                    className="min-w-11 max-sm:px-0"
                  >
                    <Download aria-hidden />
                    <span aria-hidden="true" className="max-sm:hidden">
                      {t('open.save')}
                    </span>
                  </Button>
                </li>
              ))}
            </ul>
          </section>
        )}
      </div>
    </Envelope>
  )
}
