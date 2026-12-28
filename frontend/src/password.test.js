import { expect, test } from 'vite-plus/test'
import { alphabet, newPassword } from './password'

test('a generated password is long, from the secure source, and has no favourite characters', () => {
  let asked = 0
  const real = crypto.getRandomValues.bind(crypto)
  crypto.getRandomValues = (a) => (asked++, real(a))
  try {
    const p = newPassword()
    expect(p).toHaveLength(20)
    expect([...p].every((c) => alphabet.includes(c))).toBe(true)
    expect(newPassword()).not.toBe(p)
    expect(asked).toBeGreaterThan(1)
  } finally {
    crypto.getRandomValues = real
  }
  // bytes over the last whole turn of the alphabet are thrown away
  let turn = 0
  expect(newPassword(3, (a) => a.fill(turn++ ? 1 : 255))).toBe(alphabet[1].repeat(3))
})
