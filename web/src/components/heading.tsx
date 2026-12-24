import { useEffect, useRef, type ReactNode } from 'react'

/**
 * The h1 of a page or of a step that replaces the page. It takes focus when it appears, so keyboard and screen
 * reader users land on the new content, and it names the browser tab.
 */
export function PageHeading({
  title,
  className = '',
  children,
}: {
  title: string
  className?: string
  children?: ReactNode
}) {
  const ref = useRef<HTMLHeadingElement>(null)
  useEffect(() => {
    ref.current?.focus()
  }, [])
  useEffect(() => {
    document.title = `${title} · CinderSeal`
  }, [title])
  return (
    <div className={`grid gap-2 ${className}`}>
      <h1 ref={ref} tabIndex={-1} className="text-xl sm:text-2xl">
        {title}
      </h1>
      {children && <div className="max-w-[60ch] text-muted">{children}</div>}
    </div>
  )
}

/** Names a group of rows or fields: a small capital label on a hairline, with an optional count. */
export function SectionHeading({
  id,
  count,
  children,
  aside,
}: {
  id?: string
  count?: number
  children: ReactNode
  aside?: ReactNode
}) {
  return (
    <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-1 border-b border-line pb-2">
      <h2 id={id} className="eyebrow flex items-center gap-2">
        {children}
        {count !== undefined && (
          <span className="rounded-full bg-flap px-2 py-px tracking-normal text-ink tabular-nums shadow-[inset_0_0_0_1px_var(--line)]">
            {count}
          </span>
        )}
      </h2>
      {aside}
    </div>
  )
}
