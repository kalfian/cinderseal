import { CircleAlert, Eye, EyeOff } from 'lucide-react'
import { useId, useState, type ComponentProps, type ReactNode } from 'react'
import { useI18n } from '../i18n'

export const CONTROL =
  'w-full min-h-11 rounded-base border border-edge bg-field px-3 py-2 text-ink transition-colors duration-100 enabled:hover:border-ink ' +
  '[&[readonly]]:bg-flap aria-invalid:border-wax-text aria-invalid:shadow-[inset_0_0_0_1px_var(--wax-text)] disabled:opacity-55'

interface FieldProps {
  label: ReactNode
  hint?: ReactNode
  error?: string
}

export function FieldError({ id, children }: { id?: string; children?: string }) {
  if (!children) return null
  return (
    <p id={id} className="flex gap-1.5 text-sm font-semibold text-wax-text">
      <CircleAlert aria-hidden className="mt-0.5 size-4 shrink-0" />
      <span>{children}</span>
    </p>
  )
}

/** Label, control, hint and error, tied together for assistive technology. */
export function Field({
  label,
  hint,
  error,
  children,
}: FieldProps & {
  children: (control: { id: string; 'aria-describedby'?: string; 'aria-invalid'?: true }) => ReactNode
}) {
  const id = useId()
  const describedBy = [hint && `${id}-hint`, error && `${id}-error`].filter(Boolean).join(' ')
  return (
    <div className="grid gap-1.5">
      <label htmlFor={id} className="justify-self-start font-semibold">
        {label}
      </label>
      {children({ id, 'aria-describedby': describedBy || undefined, 'aria-invalid': error ? true : undefined })}
      <FieldError id={`${id}-error`}>{error}</FieldError>
      {hint && (
        <p id={`${id}-hint`} className="text-sm text-muted">
          {hint}
        </p>
      )}
    </div>
  )
}

export function TextField({ label, hint, error, className = '', ...props }: ComponentProps<'input'> & FieldProps) {
  return (
    <Field label={label} hint={hint} error={error}>
      {(control) => <input {...control} {...props} className={`${CONTROL} ${className}`} />}
    </Field>
  )
}

export function PasswordField({ label, hint, error, className = '', ...props }: ComponentProps<'input'> & FieldProps) {
  const { t } = useI18n()
  const [shown, setShown] = useState(false)
  const toggle = t(shown ? 'action.hidePassword' : 'action.showPassword')
  return (
    <Field label={label} hint={hint} error={error}>
      {(control) => (
        <div className="relative">
          <input
            autoCapitalize="none"
            spellCheck={false}
            {...control}
            {...props}
            type={shown ? 'text' : 'password'}
            className={`${CONTROL} pr-12 ${shown ? 'font-mono' : ''} ${className}`}
          />
          <button
            type="button"
            title={toggle}
            aria-label={toggle}
            onClick={() => setShown(!shown)}
            className="absolute inset-y-0 right-0 grid w-11 place-items-center rounded-base text-muted -outline-offset-6 hover:text-ink"
          >
            {shown ? <EyeOff aria-hidden className="size-5" /> : <Eye aria-hidden className="size-5" />}
          </button>
        </div>
      )}
    </Field>
  )
}
