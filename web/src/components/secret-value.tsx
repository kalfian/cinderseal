import { CopyButton } from './copy'

/** Something shown only once, such as a token or a temporary password: the value, and the button that copies it. */
export function SecretValue({ label, value, copyLabel }: { label: string; value: string; copyLabel: string }) {
  return (
    <div className="grid gap-3 rounded-base bg-field p-3 shadow-[inset_0_0_0_1px_var(--line)]">
      <code aria-label={label} className="px-0.5 font-mono break-all select-all">
        {value}
      </code>
      <div className="flex flex-wrap gap-2">
        <CopyButton text={value} label={copyLabel} look="wax" className="w-full" />
      </div>
    </div>
  )
}
