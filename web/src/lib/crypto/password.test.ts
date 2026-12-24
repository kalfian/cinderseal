// @vitest-environment node
import { afterEach, describe, expect, it, vi } from 'vitest'
import { generatePassword } from './password'

afterEach(() => vi.restoreAllMocks())

describe('generatePassword', () => {
  const samples = Array.from({ length: 2000 }, generatePassword)

  it('uses hyphenated groups without look-alikes', () => {
    for (const password of samples) expect(password).toMatch(/^[a-hjkmnp-z2-9]{4}(-[a-hjkmnp-z2-9]{4}){5}$/)
    expect(new Set(samples).size).toBe(samples.length)
  })

  it('uses all 31 characters about equally often', () => {
    const counts = new Map<string, number>()
    for (const char of samples.join('').replaceAll('-', '')) counts.set(char, (counts.get(char) ?? 0) + 1)
    expect(counts.size).toBe(31)
    // Mean 1548, standard deviation 39: 8 deviations never fail by chance.
    for (const count of counts.values()) expect(Math.abs(count - 48000 / 31)).toBeLessThan(312)
  })

  it('rejects bytes that would bias the result', () => {
    let next = 240
    vi.spyOn(crypto, 'getRandomValues').mockImplementation((array) => {
      const target = array as unknown as Uint8Array
      for (let i = 0; i < target.length; i++) target[i] = next++ % 256
      return array
    })
    // 240..247 map to the last 8 characters, 248..255 are skipped, then 0.. starts the alphabet.
    expect(generatePassword()).toBe('2345-6789-abcd-efgh-jkmn-pqrs')
  })
})
