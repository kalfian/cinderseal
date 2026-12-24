import { useId, useState } from 'react'
import { useI18n } from '../i18n'
import { Button } from './button'
import { FieldError } from './field'
import { Form } from './form'
import { LeaveGuard } from './leave-guard'

/** Ends a screen that shows a secret once: the way out opens only after the reader confirms having it. */
export function Acknowledge({
  label,
  reminder,
  leaveTitle,
  leaveBody,
  onDone,
}: {
  label: string
  reminder: string
  leaveTitle: string
  leaveBody: string
  onDone: () => void
}) {
  const { t } = useI18n()
  const id = useId()
  const [saved, setSaved] = useState(false)
  const [errors, setErrors] = useState<object>()
  const missing = Boolean(errors) && !saved
  return (
    <>
      <Form
        errors={errors}
        onSubmit={() => (saved ? onDone() : setErrors({}))}
        className="border-t border-line pt-5 sm:grid-cols-[minmax(0,1fr)_auto] sm:items-start sm:gap-x-8"
      >
        <div className="grid gap-1">
          <label className="flex min-h-11 items-center gap-3 font-semibold">
            <input
              type="checkbox"
              checked={saved}
              onChange={(event) => setSaved(event.target.checked)}
              aria-invalid={missing || undefined}
              aria-describedby={missing ? `${id}-error` : undefined}
              className="size-5 shrink-0 accent-wax"
            />
            {label}
          </label>
          <FieldError id={`${id}-error`}>{missing ? reminder : undefined}</FieldError>
        </div>
        <Button type="submit" look="wax" className="sm:min-w-32">
          {t('action.done')}
        </Button>
      </Form>
      {!saved && (
        <LeaveGuard
          title={leaveTitle}
          body={leaveBody}
          stay={t('result.leave.stay')}
          leave={t('result.leave.go')}
        />
      )}
    </>
  )
}
