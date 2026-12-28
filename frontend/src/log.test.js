import { expect, test } from 'vite-plus/test'
import { matches } from './log'

test('the live log is filtered by words, and a leading dash excludes', () => {
  const e = { action: 'drop', rule: 'default', protocol: 'TCP', source: '192.0.2.7', source_port: 5, target: '10.0.0.2', target_port: 443 }
  expect(['', '443', 'drop tcp', '-80', '-', 'forged -443', '-443', 'drop -tcp'].map((w) => matches(e, w))).toEqual([
    true,
    true,
    true,
    true,
    true,
    false,
    false,
    false,
  ])
  expect(matches({ suppressed: 5 }, 'anything')).toBe(true)
})
