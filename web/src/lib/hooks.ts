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
  return { ...state, reload, setData }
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
