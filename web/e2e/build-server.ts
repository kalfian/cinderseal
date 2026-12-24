import { execFileSync } from 'node:child_process'
import { mkdtempSync, rmSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join } from 'node:path'

export default function buildServer() {
  const dir = mkdtempSync(join(tmpdir(), 'cinderseal-e2e-'))
  const binary = join(dir, 'cinderseal')
  execFileSync('go', ['build', '-o', binary, './cmd/cinderseal'], { cwd: join(import.meta.dirname, '../..'), stdio: 'inherit' })
  process.env.CINDERSEAL_E2E_BINARY = binary
  return () => rmSync(dir, { recursive: true, force: true })
}
