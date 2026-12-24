import { expect, it } from 'vitest'
import { oneLink, splitFragment } from './one-link'

it('carries any password in the fragment', () => {
  for (const password of ['plain-words', 'with . # % / ? and ü 🔥']) {
    const url = new URL(oneLink('https://seal.example.com/s/id#KEY', password))
    expect(url.pathname + url.search).toBe('/s/id')
    expect(splitFragment(url.hash.slice(1))).toEqual({ linkKey: 'KEY', password })
  }
})

it('asks for the password when the link holds none or a broken one', () => {
  expect(splitFragment('KEY')).toEqual({ linkKey: 'KEY' })
  expect(splitFragment('KEY.')).toEqual({ linkKey: 'KEY', password: undefined })
  expect(splitFragment('KEY.%E0%A4')).toEqual({ linkKey: 'KEY' })
})
