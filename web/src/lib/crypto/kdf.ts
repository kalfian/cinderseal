import type { Argon2Request, Argon2Response } from './argon2.worker'

/** Runs Argon2id off the main thread. Only environments without Worker (tests) run it directly. */
export async function derivePasswordKey(
  password: Uint8Array<ArrayBuffer>,
  salt: Uint8Array<ArrayBuffer>,
): Promise<Uint8Array<ArrayBuffer>> {
  if (typeof Worker === 'undefined') {
    const { argon2 } = await import('./argon2')
    return argon2(password, salt)
  }

  const worker = new Worker(new URL('./argon2.worker.ts', import.meta.url), { type: 'module' })
  try {
    return await new Promise((resolve, reject) => {
      worker.onmessage = ({ data }: MessageEvent<Argon2Response>) => {
        if ('hash' in data) resolve(data.hash)
        else reject(new Error(`Key derivation failed: ${data.error}`))
      }
      worker.onerror = (event) => reject(new Error(`Key derivation worker failed: ${event.message || 'could not load'}`))
      worker.onmessageerror = () => reject(new Error('Key derivation worker sent an unreadable message'))
      worker.postMessage({ password, salt } satisfies Argon2Request)
    })
  } finally {
    worker.terminate()
  }
}
