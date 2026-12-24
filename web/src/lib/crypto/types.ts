export interface SealContent {
  text: string
  files: File[]
}

/** Everything the server needs to store a seal, plus the secret link key for the creator. */
export interface EncryptedSeal {
  /** Unpadded base64url. Goes into the link fragment and never to the server. */
  linkKey: string
  salt: string
  linkProofHash: string
  openTokenHash: string
  blob: Blob
}

export interface DerivedKeys {
  openToken: string
  encKey: CryptoKey
}

/**
 * Public surface of src/lib/crypto/index.ts (see docs/CRYPTO.md):
 *
 *   encryptSeal(content: SealContent, password: string): Promise<EncryptedSeal>
 *   deriveLinkProof(linkKey: string): Promise<string>
 *   deriveKeys(linkKey: string, password: string, salt: string): Promise<DerivedKeys>
 *   decryptSeal(blob: ArrayBuffer, encKey: CryptoKey, salt: string): Promise<SealContent>
 *   generatePassword(): string
 *   isValidLinkKey(value: string): boolean
 *
 * Failures throw SealCryptoError with code 'invalid_link' | 'invalid_password' | 'decrypt_failed' | 'invalid_content'.
 */
export type SealCryptoErrorCode = 'invalid_link' | 'invalid_password' | 'decrypt_failed' | 'invalid_content'

export class SealCryptoError extends Error {
  constructor(readonly code: SealCryptoErrorCode, message: string = code) {
    super(message)
    this.name = 'SealCryptoError'
  }
}
