import { expect, it } from 'vitest'
import { publicOrigin } from './public-origin'

it('prefers the configured address, unless it only works on the server itself', () => {
  expect(publicOrigin('https://seal.example.com')).toBe('https://seal.example.com')
  for (const local of ['http://localhost:8080', 'http://127.0.0.1:8080', 'http://[::1]:8080']) {
    expect(publicOrigin(local)).toBe(window.location.origin)
  }
})
