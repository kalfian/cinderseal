import { argon2 } from './argon2'

export interface Argon2Request {
  password: Uint8Array<ArrayBuffer>
  salt: Uint8Array<ArrayBuffer>
}

export type Argon2Response = { hash: Uint8Array<ArrayBuffer> } | { error: string }

self.onmessage = async (event: MessageEvent<Argon2Request>) => {
  let response: Argon2Response
  try {
    response = { hash: await argon2(event.data.password, event.data.salt) }
  } catch (error) {
    // A rejected promise in a worker does not reach the page's error event, so report it explicitly.
    response = { error: error instanceof Error ? error.message : 'unknown error' }
  }
  self.postMessage(response)
}
