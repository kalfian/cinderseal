import type { ReactNode } from 'react'
import { PageHeading } from '../../components/heading'
import { SealMark } from '../../components/seal-mark'
import { Sheet } from '../../components/sheet'
import { useI18n } from '../../i18n'

/** The front door: the seal and its promise beside the form. On a phone the promise is one line above it. */
export function AuthPage({ title, intro, children }: { title: string; intro?: string; children: ReactNode }) {
  const { t } = useI18n()
  return (
    <div className="grid gap-7 md:grid-cols-[minmax(0,1fr)_minmax(0,27rem)] md:items-start md:gap-16 md:pt-6">
      <div className="flex items-center gap-4 md:sticky md:top-10 md:flex-col md:items-start md:gap-9 md:pt-8">
        <SealMark className="size-14 shrink-0 md:size-44" />
        <p className="display text-lg md:text-3xl">
          {/* Breaks only after a comma, in either language. */}
          {t('app.tagline')
            .split(/(?<=,) /)
            .map((part) => (
              <span key={part} className="inline-block whitespace-pre md:block">
                {part}{' '}
              </span>
            ))}
        </p>
      </div>
      <Sheet className="grid content-start gap-6 p-5 sm:p-9">
        <PageHeading title={title}>{intro}</PageHeading>
        {children}
      </Sheet>
    </div>
  )
}
