// Time periods, in the words of the list.
import { t, weekday } from './i18n'

export const weekdays = ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun']

export function describe(d) {
  if (d.type === 'single') return t('From {from} to {to}', { from: d.start?.replace('T', ' '), to: d.end?.replace('T', ' ') })
  const days = weekdays.filter((x) => d.weekdays?.includes(x))
  const on = days.length === 7 ? t('every day') : days.map((x) => weekday(x)).join(', ')
  if (d.from === d.to) return t('The whole day: {days}', { days: on })
  return t(d.to < d.from ? 'From {from} to {to} of the next day: {days}' : 'From {from} to {to}: {days}', {
    from: d.from,
    to: d.to,
    days: on,
  })
}
