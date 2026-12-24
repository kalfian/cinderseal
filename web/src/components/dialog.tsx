import { useEffect, useId, useRef, type ReactNode } from 'react'
import { useI18n } from '../i18n'
import { useAction } from '../lib/hooks'
import { Button } from './button'
import { ErrorNotice } from './notice'

/** Mount it to open it. Focus moves in on open and returns to the opener on close. */
export function Dialog({
  title,
  onClose,
  children,
}: {
  title: string
  /** Leave out when the dialog must be answered: Escape then does nothing. */
  onClose?: () => void
  children: ReactNode
}) {
  const ref = useRef<HTMLDialogElement>(null)
  const titleId = useId()
  useEffect(() => {
    const dialog = ref.current!
    const opener = document.activeElement
    dialog.showModal()
    dialog.querySelector<HTMLElement>('[data-autofocus]')?.focus()
    return () => {
      dialog.close()
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus()
    }
  }, [])
  return (
    <dialog
      ref={ref}
      aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault()
        onClose?.()
      }}
      onKeyDown={(event) => {
        // A second Escape would close a native dialog without asking.
        if (event.key !== 'Escape') return
        event.preventDefault()
        onClose?.()
      }}
      // On a phone it is a sheet from the bottom edge, where thumbs reach; from sm up it is centred.
      className={
        'm-auto max-h-[calc(100dvh-2rem)] w-[min(30rem,calc(100vw-2rem))] overflow-y-auto rounded-sheet bg-paper p-5 text-base text-ink shadow-over sm:p-7 ' +
        'max-sm:mb-0 max-sm:w-full max-sm:max-w-none max-sm:rounded-b-none max-sm:pb-[max(1.25rem,env(safe-area-inset-bottom))]'
      }
    >
      <h2 id={titleId} className="display mb-3 text-xl">
        {title}
      </h2>
      {children}
    </dialog>
  )
}

export const DIALOG_ACTIONS = 'mt-6 flex flex-col-reverse gap-3 sm:flex-row sm:justify-end'

/** Asks before something that cannot be taken back. Stays open and explains when the action fails. */
export function ConfirmDialog({
  title,
  body,
  confirm,
  cancel,
  look = 'ember',
  onConfirm,
  onClose,
}: {
  title: string
  body: ReactNode
  confirm: ReactNode
  cancel?: string
  look?: 'ember' | 'wax'
  onConfirm: () => Promise<unknown> | void
  onClose: () => void
}) {
  const { t } = useI18n()
  const { busy, error, run } = useAction()
  return (
    <Dialog title={title} onClose={onClose}>
      <div className="grid gap-4">
        <p className="text-muted">{body}</p>
        <ErrorNotice error={error} />
      </div>
      <div className={DIALOG_ACTIONS}>
        <Button data-autofocus onClick={onClose}>
          {cancel ?? t('action.cancel')}
        </Button>
        <Button look={look} busy={busy} onClick={() => run(async () => onConfirm())}>
          {confirm}
        </Button>
      </div>
    </Dialog>
  )
}
