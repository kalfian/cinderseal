import type { ReactNode } from 'react'
import { PageHeading } from '../../components/heading'
import { SealMark } from '../../components/seal-mark'
import { useI18n } from '../../i18n'

/** The front door: the seal and its promise beside the form. */
export function AuthPage({ title, intro, children }: { title: string; intro?: string; children: ReactNode }) {
  const { t } = useI18n()
  return (
    <div className="grid gap-8 md:grid-cols-[1fr_minmax(0,26rem)] md:gap-16 md:pt-8">
      <div className="flex items-center gap-4 md:flex-col md:items-start md:gap-8">
        <SealMark className="size-16 shrink-0 md:size-56" />
        <p className="display text-lg md:max-w-72 md:text-2xl">
          {/* Breaks only after a comma, in either language. */}
          {t('app.tagline')
            .split(/(?<=,) /)
            .map((part) => (
              <span key={part} className="inline-block whitespace-pre">
                {part}{' '}
              </span>
            ))}
        </p>
      </div>
      <div className="grid content-start gap-6 rounded-base bg-paper p-5 shadow-sheet sm:p-8">
        <PageHeading title={title}>{intro}</PageHeading>
        {children}
      </div>
    </div>
  )
}
