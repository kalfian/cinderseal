/**
 * One link that opens a seal alone, as in docs/CRYPTO.md. Only for seals that burn after one view: for others a
 * leaked link would keep working. The password stays in the fragment, which browsers do not send to the server.
 */
export function oneLink(link: string, password: string): string {
  return `${link}.${encodeURIComponent(password)}`
}

/** Splits the fragment of a seal link, without its "#". */
export function splitFragment(fragment: string): { linkKey: string; password?: string } {
  const dot = fragment.indexOf('.')
  if (dot < 0) return { linkKey: fragment }
  const linkKey = fragment.slice(0, dot)
  try {
    return { linkKey, password: decodeURIComponent(fragment.slice(dot + 1)) || undefined }
  } catch {
    return { linkKey } // the page asks for the password
  }
}
