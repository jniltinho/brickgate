import { expect, test } from 'vite-plus/test'
import { arrange } from './list'

const rows = ['Host 10', 'host 9', 'Ünique', 'zebra'].map((name, i) => ({
  id: name,
  types: [i % 2 ? 'b' : 'a'],
  text: name.toLowerCase(),
  sort: { name, n: -i },
}))
const names = (state) => arrange(rows, { find: '', type: '', sort: '', ...state }).map((r) => r.id)

test('lines are found by every word, by type, and sorted as people count', () => {
  expect(names({})).toEqual(['Host 10', 'host 9', 'Ünique', 'zebra'])
  expect(names({ sort: 'name' })).toEqual(['host 9', 'Host 10', 'Ünique', 'zebra'])
  expect(names({ sort: '-name' })[0]).toBe('zebra')
  expect(names({ sort: 'n' })[0]).toBe('zebra')
  expect(names({ find: '10 host' })).toEqual(['Host 10'])
  expect(names({ type: 'b' })).toEqual(['host 9', 'zebra'])
})
