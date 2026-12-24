/**
 * An account, as the first letter of its name in an ink circle. The letter is drawn by CSS, so it is decoration
 * and not part of the text around it. `quiet` is for an account that cannot be used.
 */
export function Initial({ username, quiet = false }: { username: string; quiet?: boolean }) {
  return (
    <span
      aria-hidden="true"
      data-initial={[...username][0]}
      className={`grid size-8 shrink-0 place-items-center rounded-full text-sm font-bold uppercase before:content-[attr(data-initial)] ${
        quiet ? 'bg-flap text-muted shadow-[inset_0_0_0_1px_var(--edge)]' : 'bg-ink text-paper'
      }`}
    />
  )
}
