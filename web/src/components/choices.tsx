import { useId, type ReactNode } from 'react'
import { FieldError } from './field'

export interface Choice<V extends string> {
  value: V
  label: ReactNode
  hint?: ReactNode
}

const FOCUS = 'has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink'

/** A short option: a chip that fills with ink when chosen. The native input stays, for keyboards and screen readers. */
function Chip({ name, choice: { value, label }, checked, onChange }: OptionProps) {
  return (
    <label
      className={
        'relative flex min-h-11 flex-1 basis-[5.5rem] items-center justify-center rounded-base border border-edge bg-field px-3 py-2 text-center leading-5 transition-colors duration-100 ' +
        'hover:border-ink has-checked:border-ink has-checked:bg-ink has-checked:font-semibold has-checked:text-paper ' +
        'forced-colors:has-checked:bg-[Highlight] forced-colors:has-checked:text-[HighlightText] ' +
        FOCUS
      }
    >
      <input
        type="radio"
        name={name}
        value={value}
        checked={checked}
        onChange={onChange}
        className="absolute inset-0 size-full cursor-pointer opacity-0"
      />
      <span>{label}</span>
    </label>
  )
}

interface OptionProps {
  type?: 'radio' | 'checkbox'
  name: string
  choice: Choice<string>
  checked: boolean
  invalid?: boolean
  onChange: () => void
}

/** An option that needs a sentence: a row with its explanation. */
function Row({ type = 'radio', name, choice: { value, label, hint }, checked, invalid, onChange }: OptionProps) {
  return (
    <label
      className={
        'relative flex min-h-11 gap-3 rounded-base border border-edge bg-field px-3.5 py-3 transition-colors duration-100 hover:border-ink ' +
        'has-checked:border-ink has-checked:shadow-[inset_0_0_0_1px_var(--ink)] ' +
        FOCUS +
        (hint ? ' items-start' : ' items-center')
      }
    >
      <input
        type={type}
        name={name}
        value={value}
        checked={checked}
        aria-invalid={invalid || undefined}
        onChange={onChange}
        className={`size-[1.125rem] shrink-0 accent-wax outline-none ${hint ? 'mt-[0.1875rem]' : ''}`}
      />
      <span className="min-w-0">
        <span className={hint ? 'block font-semibold' : ''}>{label}</span>
        {hint && <span className="block text-sm text-muted">{hint}</span>}
      </span>
    </label>
  )
}

const LEGEND = 'mb-2 font-semibold'

/** Native radios. Short options are chips that share each line evenly; options with a hint stack as rows. */
export function Choices<V extends string>({
  legend,
  options,
  value,
  onChange,
  children,
}: {
  legend: string
  options: readonly Choice<V>[]
  value: V
  onChange: (value: V) => void
  children?: ReactNode
}) {
  const name = useId()
  const rows = options.some((option) => option.hint)
  const Option = rows ? Row : Chip
  return (
    <fieldset className="grid min-w-0 gap-2">
      <legend className={LEGEND}>{legend}</legend>
      <div className={rows ? 'grid gap-2' : 'flex flex-wrap gap-2'}>
        {options.map((option) => (
          <Option
            key={option.value}
            name={name}
            choice={option}
            checked={option.value === value}
            onChange={() => onChange(option.value)}
          />
        ))}
      </div>
      {children}
    </fieldset>
  )
}

/** Native checkboxes, for when several options can apply. */
export function MultiChoices<V extends string>({
  legend,
  options,
  values,
  error,
  onChange,
}: {
  legend: string
  options: readonly Choice<V>[]
  values: readonly V[]
  error?: string
  onChange: (values: V[]) => void
}) {
  const id = useId()
  return (
    <fieldset className="grid min-w-0 gap-2" aria-describedby={error ? `${id}-error` : undefined}>
      <legend className={LEGEND}>{legend}</legend>
      <FieldError id={`${id}-error`}>{error}</FieldError>
      {options.map((option) => (
        <Row
          key={option.value}
          type="checkbox"
          name={id}
          choice={option}
          checked={values.includes(option.value)}
          invalid={Boolean(error)}
          onChange={() =>
            onChange(
              values.includes(option.value)
                ? values.filter((value) => value !== option.value)
                : [...values, option.value],
            )
          }
        />
      ))}
    </fieldset>
  )
}
