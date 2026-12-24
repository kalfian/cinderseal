import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useI18n } from '../i18n'
import type { Paged } from '../lib/hooks'
import { Button } from './button'
import { ErrorNotice } from './notice'

/**
 * A list that grows by pages. After loading, the focus moves to the first new row: the button may be gone, and
 * otherwise it would sit below everything that was just loaded.
 */
export function PagedList({ list, count, className, children }: {
  list: Pick<Paged<unknown>, 'hasMore' | 'loadingMore' | 'moreError' | 'more'>
  count: number
  /** For the list itself. */
  className?: string
  children: ReactNode
}) {
  const { t, plural } = useI18n()
  const rows = useRef<HTMLUListElement>(null)
  const before = useRef<number>(undefined)
  const [added, setAdded] = useState(0)

  useEffect(() => {
    const first = before.current
    if (first === undefined || count <= first) return
    before.current = undefined
    setAdded(count - first)
    const row = rows.current?.children[first]
    if (row instanceof HTMLElement) {
      row.tabIndex = -1
      row.focus()
    }
  }, [count])

  return (
    <div className="grid gap-4">
      <ul ref={rows} className={className}>
        {children}
      </ul>
      <p role="status" className="sr-only">
        {list.loadingMore ? t('app.loading') : added > 0 && plural('list.added', added)}
      </p>
      <ErrorNotice error={list.moreError} />
      {list.hasMore && (
        <Button
          className="justify-self-start"
          // Not disabled while loading, which would drop the focus.
          aria-disabled={list.loadingMore || undefined}
          onClick={() => {
            if (list.loadingMore) return
            before.current = count
            setAdded(0)
            list.more()
          }}
        >
          {t('list.more')}
        </Button>
      )}
    </div>
  )
}
