import { useEffect, useRef, type ReactNode } from 'react'

/** Browser validation bubbles are replaced by our own messages; focus goes to the first field that has one. */
export function Form({
  errors,
  onSubmit,
  className = '',
  children,
}: {
  /** A new object for every failed submit. */
  errors?: object
  onSubmit: () => void
  className?: string
  children: ReactNode
}) {
  const ref = useRef<HTMLFormElement>(null)
  useEffect(() => {
    if (errors) ref.current?.querySelector<HTMLElement>('[aria-invalid="true"]')?.focus()
  }, [errors])
  return (
    <form
      ref={ref}
      noValidate
      className={`grid gap-5 ${className}`}
      onSubmit={(event) => {
        event.preventDefault()
        event.stopPropagation()
        onSubmit()
      }}
    >
      {children}
    </form>
  )
}
