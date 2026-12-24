import { useEffect } from 'react'
import { useBlocker } from 'react-router'
import { ConfirmDialog } from './dialog'

/** Asks before leaving the page, inside the app and (with the browser's own prompt) on reload or close. */
export function LeaveGuard({ title, body, stay, leave }: { title: string; body: string; stay: string; leave: string }) {
  const blocker = useBlocker(true)
  useEffect(() => {
    const onBeforeUnload = (event: BeforeUnloadEvent) => event.preventDefault()
    window.addEventListener('beforeunload', onBeforeUnload)
    return () => window.removeEventListener('beforeunload', onBeforeUnload)
  }, [])
  if (blocker.state !== 'blocked') return null
  return (
    <ConfirmDialog
      title={title}
      body={body}
      confirm={leave}
      cancel={stay}
      onConfirm={() => blocker.proceed()}
      onClose={() => blocker.reset()}
    />
  )
}
