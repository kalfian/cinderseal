import { argon2id } from 'hash-wasm'

/** Argon2id with the fixed version 1 parameters from docs/CRYPTO.md. Blocks its thread while it runs. */
export async function argon2(password: Uint8Array, salt: Uint8Array): Promise<Uint8Array<ArrayBuffer>> {
  const hash = await argon2id({
    password,
    salt,
    memorySize: 65536,
    iterations: 3,
    parallelism: 1,
    hashLength: 32,
    outputType: 'binary',
  })
  return new Uint8Array(hash)
}
