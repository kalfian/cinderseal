import { useI18n } from '../i18n'

export function Meter({ label, text, used, max }: { label: string; text: string; used: number; max: number }) {
  const over = used > max
  return (
    <div className="grid gap-1.5">
      <p className={`text-sm tabular-nums ${over ? 'font-semibold text-wax-text' : 'text-muted'}`}>{text}</p>
      <progress aria-label={label} value={Math.min(used, max)} max={max || 1} className={`quiet ${over ? 'over' : ''}`} />
    </div>
  )
}

/** `value` from 0 to 1, or undefined while the end is unknown. */
export function WorkProgress({ label, value }: { label: string; value?: number }) {
  const { locale } = useI18n()
  return (
    <div className="grid gap-2">
      <div className="flex items-baseline justify-between gap-4">
        <p role="status" className="font-semibold">
          {label}
        </p>
        {value !== undefined && (
          <span aria-hidden="true" className="text-sm text-muted tabular-nums">
            {new Intl.NumberFormat(locale, { style: 'percent' }).format(value)}
          </span>
        )}
      </div>
      <progress aria-label={label} value={value} max={1} />
    </div>
  )
}
