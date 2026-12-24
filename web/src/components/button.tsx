import type { ComponentProps } from 'react'
import { Link, type LinkProps } from 'react-router'

/** Wax commits, ember destroys, outline is everything else. */
type Look = 'wax' | 'ember' | 'outline' | 'plain'

const BASE =
  'inline-flex min-h-11 items-center justify-center gap-2 rounded-base px-4 py-2 text-center font-semibold transition-colors ' +
  'disabled:cursor-not-allowed disabled:opacity-55 aria-disabled:cursor-not-allowed aria-disabled:opacity-55 [&_svg]:size-[1.125rem] [&_svg]:shrink-0'

const LOOKS: Record<Look, string> = {
  wax: 'bg-wax text-on-wax enabled:hover:bg-wax-hover [a&]:hover:bg-wax-hover active:translate-y-px',
  ember: 'bg-ember-fill text-on-ember enabled:hover:bg-ember-hover active:translate-y-px',
  outline: 'border border-edge bg-field text-ink enabled:hover:border-ink [a&]:hover:border-ink active:translate-y-px',
  plain: 'px-3 text-ink underline decoration-edge underline-offset-4 hover:decoration-ink',
}

export function Button({
  look = 'outline',
  busy = false,
  className = '',
  children,
  disabled,
  ...props
}: ComponentProps<'button'> & { look?: Look; busy?: boolean }) {
  return (
    <button
      type="button"
      {...props}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={`${BASE} ${LOOKS[look]} ${className}`}
    >
      {children}
      {busy && <BusyDots />}
    </button>
  )
}

function BusyDots() {
  return (
    <span aria-hidden="true" className="inline-flex gap-1 motion-safe:animate-pulse">
      <span className="size-1 rounded-full bg-current" />
      <span className="size-1 rounded-full bg-current" />
      <span className="size-1 rounded-full bg-current" />
    </span>
  )
}

export function ButtonLink({ look = 'outline', className = '', ...props }: LinkProps & { look?: Look }) {
  return <Link {...props} className={`${BASE} ${LOOKS[look]} ${className}`} />
}

export function TextLink({ className = '', ...props }: LinkProps) {
  return (
    <Link
      {...props}
      className={`inline-flex min-h-11 items-center gap-1.5 font-semibold underline decoration-edge underline-offset-4 hover:decoration-ink ${className}`}
    />
  )
}
