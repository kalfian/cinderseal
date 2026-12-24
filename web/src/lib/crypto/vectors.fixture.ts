import { toBase64Url } from './encoding'

/**
 * Known answers for docs/CRYPTO.md, computed without this module, Web Crypto or hash-wasm:
 * - pwKey: `openssl kdf ARGON2ID` (OpenSSL 3.5.10)
 * - HKDF and SHA-256: Python's hmac and hashlib, following RFC 5869
 * - AES-256-GCM: Python GHASH and counter mode over `openssl enc -aes-256-ecb` blocks
 *
 * Inputs: link key 00..1f, salt a0..af, IV 10..1b, and the password and content below.
 */
export const VECTOR = {
  // Decomposed on purpose (e + U+0301): only NFC normalization gives pwKey.
  password: 'Cafe\u0301-pa\u00df-\u{1F511}',
  text: 'h\u00e9llo\n',
  file: { name: 'n\u00f6te.txt', type: 'text/plain', bytes: [1, 2, 3] },
  // Built from its pattern, because secret scanners flag it as a literal.
  linkKey: toBase64Url(Uint8Array.from({ length: 32 }, (_, i) => i)),
  salt: 'oKGio6SlpqeoqaqrrK2urw',
  linkProof: 'tWltiE1dEbWr-UitvHl8Alku6ZkVorYLEcZxIll0zW4',
  linkProofHash: 'giOK2pRQmDhXrHhVRw9nC-A3RHl24CKNs4hgUCECQcI',
  openToken: 'O9-L5w3NaukpIT3MppgKLtNESWOhLyLd_Pga1oAVGh4',
  openTokenHash: 'rdZw_e5SsaGU620E2GLrLCah0czKulqkveUcDNJndac',
  pwKey: 'a9a542a9ee76645331066e898e5433ce9609eb62afec2006dfd22a9ff764f6c0',
  encKey: '5a65fd0f550542a862d6fa1184fb2ae02a8ae31862fdd6326c20aaa4f79f46cb',
  iv: '101112131415161718191a1b',
  blobBase64:
    'EBESExQVFhcYGRobkW6kXWywrmxqGsOb21dXorUz0wmOjNEjigow2KuF+sSNSG9MQpKAvU5D3thF5G6Ua61er30oF+razjebPvAo' +
    'Fqu1qZtHLdcyocHmy5nMVJCq484tKbpncvvC6VhaPEJgontZ8+4t0UOsvUBf7bFOm63d5Q6B+j6RyAD+6m4yZ7YHL2lZMsExl5et' +
    'KNfHFR8RtyvSAmmBqIa27OLa8QIPLb7PnL4f70rGXMaBOvSNasc52MAmu2egp7y98+ql92Lyz0H/SwsL4o7EmMYpIu49oFehT7pR' +
    'EVVXeXfW0FZm/OwLnlPuGp2kT+jDPvX6JCHAFEGmom3ciBsshz3W9Rnfv1V6g2th5VNHcHW2H2hc3u+o5w1qfEvznq47qirxCZhk' +
    'g4bFRIJztdGAagR7Ry5u3rMADCTcFPHCqz2y1wGmraMYY7NvDGdQsmccMeckr4yfh7Czs99Vjzc+liuWDK2bhbWVKIWLT67mFlap' +
    'z0a1BxeAmKcy4Kmq+Cp9tNIRSpSOhdwCZlTenI7uyCBmpDFeYVfDWofcX2yX+E4OZrTf9PTxlqs9gCHogGDhKPkTWpgwLCqR3AtT' +
    'CyZZ6j/MvdzUPqTJu6KXGHTXXvWGYZJ103tFwUiylWJqP6MboQ05saEr+DTRYAnLiZZk+twfOMTJkE0/a88IUZk+B9ovSy71T2PP' +
    'k8WWZ5hjUIDX5xF81hOOdE3p01LP5hQfW0YSrDj3X+um1cDiPGv8k3i+jArlFtA08gTagChnJlxZQC7qW0cYEx5SkHQIdq//88sG' +
    'DRzbMOxnDS8tN5yh19ibxMIWk2QCsEttXaT9j0BWcgNuQ0Ygtb1HntYA9jBT7tnwJ6Ojhn3XwwE95sUj6KwKn9okQ1zmqSOCHyUM' +
    'Onc+nO5TSL8eBVWhc0B7Ak36YZpajmTl2hYnEVurGOyai6p0twBu2SavVNvdixX+nLzRgsZTOhBSYQ/r0iUGTq7H+hobqbkGSH7X' +
    'vmnm3q1+4tkdErpKAeOWrku60DgMermvCyGKBVQ60wU/RuB7ZINGt9r4IFuNDC1Am5ncQYrPQstO61QDEb9FVkmBb9MHLSaOYUF4' +
    'PzfNzsArKfNz0CCeXoW+Ovz0nad2OT/1DwG/UGyAm4IudAuC7gp+6M2nsdtJJ9Hgfb1jD4TmsOC/ptUMrzPQLirFi3+b+hOSp3se' +
    '17ddgDUtj7pfqOE/lvofh/1FjbFTkCNJPK1FRdLLNRFcP53rSXK9K/6b6ijD+Z/2FcvQKzxL5RM2SHJiKXktQ5kwXyqj74jZavkR' +
    'gYsX5grF//xZaxZ9IuxQF+30vd6M9BUUK85eecpU9W+G4z+400ujRQnhWKrPITCw5y0tzro1qde7CegX60j+p5DJmDCJ0VqXxKBP' +
    'KsI=',
}
