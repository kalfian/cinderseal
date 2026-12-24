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

/** Text can be copied and files saved. Nothing is previewed. */
export function Contents({ content, lastView }: { content: SealContent; lastView: boolean }) {
  const { t, plural, size } = useI18n()
  return (
    <Envelope state="broken">
      <div className="grid gap-7">
        <PageHeading title={t('open.done.title')}>{t('open.done.body')}</PageHeading>
        {lastView && <Notice>{t('open.lastView')}</Notice>}
        {content.text && (
          <section aria-label={t('open.text')} className="grid gap-3">
            <pre
              tabIndex={0}
              className="max-h-[60vh] overflow-auto rounded-base border border-line bg-field p-4 font-mono text-sm break-words whitespace-pre-wrap"
            >
              {content.text}
            </pre>
            <div className="flex flex-wrap gap-2">
              <CopyButton text={content.text} label={t('open.copyText')} />
            </div>
          </section>
        )}
        {content.files.length > 0 && (
          <section className="grid gap-1">
            <h2 className="text-lg">{plural('open.files', content.files.length)}</h2>
            <p className="text-sm text-muted">{t('open.filesHint')}</p>
            <ul>
              {content.files.map((file, index) => (
                <li key={index} className="flex items-center gap-3 border-b border-line py-2">
                  <FileText aria-hidden className="size-5 shrink-0 text-muted" />
                  <span className="min-w-0 flex-1">
                    <bdi className="block break-all">{safeFileName(file.name)}</bdi>
                    <span className="text-sm text-muted tabular-nums">{size(file.size)}</span>
                  </span>
                  <Button
                    aria-label={t('open.download', { name: safeFileName(file.name) })}
                    onClick={() => saveFile(file)}
                    className="min-w-11"
                  >
                    <Download aria-hidden />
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
