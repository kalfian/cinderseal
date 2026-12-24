import { useEffect, useRef, type ReactNode } from 'react'

/**
 * The h1 of a page or of a step that replaces the page. It takes focus when it appears, so keyboard and screen
 * reader users land on the new content, and it names the browser tab.
 */
export function PageHeading({ title, className = '', children }: { title: string; className?: string; children?: ReactNode }) {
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
