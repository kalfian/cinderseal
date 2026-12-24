import type { ComponentProps } from 'react'
import { Link, type LinkProps } from 'react-router'

/** Wax commits, ember destroys, outline is everything else, plain is a quiet way out. */
type Look = 'wax' | 'ember' | 'outline' | 'plain'
/** `lg` is for the one action a page exists for. */
type Size = 'md' | 'lg'

const BASE =
  'inline-flex items-center justify-center gap-2 rounded-base text-center font-semibold transition-[background-color,border-color,box-shadow] duration-100 ' +
  'disabled:cursor-not-allowed disabled:opacity-55 aria-disabled:cursor-not-allowed aria-disabled:opacity-55 [&_svg]:shrink-0'

const SIZES: Record<Size, string> = {
  md: 'min-h-11 px-4 py-2 [&_svg]:size-[1.125rem]',
  lg: 'min-h-13 px-6 py-3 text-lg [&_svg]:size-5',
}

// A filled button is pressed wax: a darker lower edge that flattens while it is held down.
const PRESS = 'shadow-press active:translate-y-px active:shadow-none disabled:shadow-none'

const LOOKS: Record<Look, string> = {
  wax: `bg-wax text-on-wax enabled:hover:bg-wax-hover [a&]:hover:bg-wax-hover ${PRESS}`,
  ember: 'bg-ember-fill text-on-ember enabled:hover:bg-ember-hover shadow-[inset_0_-2px_0_rgb(120_40_8/0.55)] active:translate-y-px active:shadow-none',
  outline:
    'border border-edge bg-field text-ink enabled:hover:border-ink enabled:hover:bg-paper [a&]:hover:border-ink [a&]:hover:bg-paper active:translate-y-px',
  plain: 'text-ink underline decoration-edge underline-offset-4 hover:decoration-ink',
}

export function buttonClass(look: Look = 'outline', size: Size = 'md', className = '') {
  return `${BASE} ${SIZES[size]} ${LOOKS[look]} ${className}`
}

export function Button({
  look = 'outline',
  size = 'md',
  busy = false,
  className = '',
  children,
  disabled,
  ...props
}: ComponentProps<'button'> & { look?: Look; size?: Size; busy?: boolean }) {
  return (
    <button
      type="button"
      {...props}
      disabled={disabled || busy}
      aria-busy={busy || undefined}
      className={buttonClass(look, size, className)}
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

export function ButtonLink({
  look = 'outline',
  size = 'md',
  className = '',
  ...props
}: LinkProps & { look?: Look; size?: Size }) {
  return <Link {...props} className={buttonClass(look, size, className)} />
}

export function TextLink({ className = '', ...props }: LinkProps) {
  return (
    <Link
      {...props}
      className={`inline-flex min-h-11 items-center gap-1.5 font-semibold underline decoration-edge underline-offset-4 hover:decoration-ink ${className}`}
    />
  )
}
