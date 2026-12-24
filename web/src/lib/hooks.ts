import { useCallback, useEffect, useState } from 'react'

/** Loads on mount and on `reload`. Keeps the old data on screen while reloading. */
export function useLoad<T>(load: () => Promise<T>) {
  const [state, setState] = useState<{ data?: T; error?: unknown }>({})
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    let current = true
    load().then(
      (data) => current && setState({ data }),
      (error: unknown) => current && setState((previous) => ({ data: previous.data, error })),
    )
    return () => {
      current = false
    }
  }, [load, attempt])
  const reload = useCallback(() => {
    setState((previous) => ({ data: previous.data }))
    setAttempt((n) => n + 1)
  }, [])
  const setData = useCallback((data: T) => setState({ data }), [])
  /** Changes what is shown now, which may be newer than what the caller last saw. */
  const update = useCallback(
    (change: (data: T) => T) => setState((shown) => (shown.data === undefined ? shown : { data: change(shown.data) })),
    [],
  )
  return { ...state, reload, setData, update }
}

/** Runs one action at a time and keeps its error. Resolves to true on success. */
export function useAction() {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<unknown>()
  const run = useCallback(async (action: () => Promise<unknown>) => {
    setBusy(true)
    setError(undefined)
    try {
      await action()
      return true
    } catch (cause) {
      setError(cause)
      return false
    } finally {
      setBusy(false)
    }
  }, [])
  return { busy, error, run }
}

export function useNow(everyMs: number) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), everyMs)
    return () => clearInterval(timer)
  }, [everyMs])
  return now
}

export interface Paged<P> {
  data?: P
  error?: unknown
  reload: () => void
  update: (change: (data: P) => P) => void
  hasMore: boolean
  loadingMore: boolean
  moreError?: unknown
  more: () => void
}

/** Newest-first pages: `next` of one page is `before` of the following one. */
export function usePages<P extends { next: string | null }>(
  load: (before?: string) => Promise<P>,
  append: (shown: P, page: P) => P,
): Paged<P> {
  const { data, error, reload, update } = useLoad(load)
  const { busy, error: moreError, run } = useAction()
  const next = data?.next
  return {
    data,
    error,
    reload,
    update,
    hasMore: Boolean(next),
    loadingMore: busy,
    moreError,
    more: () => {
      if (!next) return
      void run(async () => {
        const page = await load(next)
        update((shown) => append(shown, page))
      })
    },
  }
}
