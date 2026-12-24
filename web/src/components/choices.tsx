import { useId, type ReactNode } from 'react'
import { FieldError } from './field'

export interface Choice<V extends string> {
  value: V
  label: ReactNode
  hint?: ReactNode
}

function Option({
  type,
  name,
  choice: { value, label, hint },
  checked,
  invalid,
  onChange,
}: {
  type: 'radio' | 'checkbox'
  name: string
  choice: Choice<string>
  checked: boolean
  invalid?: boolean
  onChange: () => void
}) {
  return (
    <label
      className={
        'relative flex min-h-11 gap-3 rounded-base border border-edge bg-field px-3 py-2 hover:border-ink ' +
        'has-checked:border-ink has-checked:shadow-[inset_0_0_0_1px_var(--ink)] ' +
        'has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink ' +
        (hint ? 'items-start' : 'items-center')
      }
    >
      <input
        type={type}
        name={name}
        value={value}
        checked={checked}
        aria-invalid={invalid || undefined}
        onChange={onChange}
        className={`size-4 shrink-0 accent-wax outline-none ${hint ? 'mt-1' : ''}`}
      />
      <span className="min-w-0">
        <span className={hint ? 'block font-semibold' : ''}>{label}</span>
        {hint && <span className="block text-sm text-muted">{hint}</span>}
      </span>
    </label>
  )
}

/** Native radios. Options with a hint stack as rows, short ones sit side by side. */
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
  return (
    <fieldset className="grid min-w-0 gap-2">
      <legend className="mb-1.5 font-semibold">{legend}</legend>
      <div className={options.some((option) => option.hint) ? 'grid gap-2' : 'flex flex-wrap gap-2'}>
        {options.map((option) => (
          <Option
            key={option.value}
            type="radio"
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
      <legend className="mb-1.5 font-semibold">{legend}</legend>
      <FieldError id={`${id}-error`}>{error}</FieldError>
      {options.map((option) => (
        <Option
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
