/**
 * The address that works for everyone, for links and commands that leave this page: a server can also be open under
 * an internal address. An unconfigured server reports localhost, so then the address in use is the better one.
 */
export function publicOrigin(baseUrl: string): string {
  const { hostname, origin } = new URL(baseUrl)
  return ['localhost', '127.0.0.1', '[::1]'].includes(hostname) ? window.location.origin : origin
}
