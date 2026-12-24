import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

/** Set CINDERSEAL_E2E_BINARY to test an existing binary, for example where Go is missing. */
export default function buildServer() {
  if (process.env.CINDERSEAL_E2E_BINARY) return
  const dir = mkdtempSync(join(tmpdir(), 'cinderseal-e2e-'))
  const binary = join(dir, 'cinderseal')
  execFileSync('go', ['build', '-o', binary, './cmd/cinderseal'], { cwd: join(import.meta.dirname, '../..'), stdio: 'inherit' })
  process.env.CINDERSEAL_E2E_BINARY = binary
  return () => rmSync(dir, { recursive: true, force: true })
}
