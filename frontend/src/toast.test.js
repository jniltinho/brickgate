import { expect, test, vi } from 'vite-plus/test'
import { dismiss, toast, toastError, toasts } from './toast'

test('what was done goes away, a problem stays until it is closed', () => {
  vi.useFakeTimers()
  toast('saved')
  toastError({ message: 'refused', issues: [{ message: 'a' }, { message: 'b' }] })
  expect(toasts.map((x) => x.text)).toEqual(['saved', 'a; b'])
  vi.advanceTimersByTime(4000)
  expect(toasts.map((x) => x.text)).toEqual(['a; b'])
  dismiss(toasts[0].id)
  expect(toasts).toEqual([])
  vi.useRealTimers()
})
