// Interface language. Source strings are English; pt-BR.js and es.js map them. t() is reactive: a new language redraws everything.
import { ref } from 'vue'
import es, { server as esServer } from './es'
import ptBR, { server as ptServer } from './pt-BR'

const dictionaries = { 'pt-BR': ptBR, es }
const messages = { 'pt-BR': ptServer, es: esServer }
export const languages = [
  ['en', 'English'],
  ['pt-BR', 'Português (Brasil)'],
  ['es', 'Español'],
]

const KEY = 'brickgate.lang'
function stored() {
  try {
    return localStorage.getItem(KEY)
  } catch {
    return null
  }
}
const known = (l) => languages.some(([id]) => id === l)
export const lang = ref(known(stored()) ? stored() : 'en')
if (globalThis.document) document.documentElement.lang = lang.value

export function setLang(l) {
  lang.value = l
  document.documentElement.lang = l
  try {
    localStorage.setItem(KEY, l)
  } catch {
    // private window: the choice lasts until reload
  }
}

// useBrowserLang takes the language of the browser, unless one was chosen here before
export function useBrowserLang() {
  const its = languages.find(([id]) => id.slice(0, 2) === navigator.language.slice(0, 2))
  if (!stored() && its) setLang(its[0])
}

const fill = (s, vars) => s.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? vars[k] : m))

// t translates an English source string and fills its {name} placeholders.
export const t = (text, vars = {}) => fill(dictionaries[lang.value]?.[text] ?? text, vars)

// serverText translates a message of the server, whose values are already in place: "{a} overlaps {b}" in the
// dictionary matches "10.0.0.0/8 overlaps LAN". A message without translation stays in English.
export function serverText(text) {
  const dictionary = messages[lang.value]
  if (!text || !dictionary) return text
  if (dictionary[text]) return dictionary[text]
  for (const [en, translated] of Object.entries(dictionary)) {
    if (!en.includes('{')) continue
    const names = []
    const pattern = en.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\{(\w+)\}/g, (_, name) => (names.push(name), '(.+)'))
    const m = text.match(new RegExp(`^${pattern}$`))
    if (m) return fill(translated, Object.fromEntries(names.map((n, i) => [n, m[i + 1]])))
  }
  return text
}

export const locale = () => (lang.value === 'en' ? 'en-US' : lang.value)
// weekday is the name of a day: 'mon' is Monday
export const weekday = (day, length = 'short') =>
  new Intl.DateTimeFormat(locale(), { weekday: length, timeZone: 'UTC' }).format(
    Date.UTC(2024, 0, ['mon', 'tue', 'wed', 'thu', 'fri', 'sat', 'sun'].indexOf(day) + 1),
  )
// zone: of the firewall, for what follows its clocks; without one, that of the browser
export const when = (ms, zone) =>
  new Intl.DateTimeFormat(locale(), { dateStyle: 'short', timeStyle: 'medium', timeZone: zone || undefined }).format(ms)
// offset is what Date.getTimezoneOffset gives, for any zone
export function offset(ms, zone) {
  if (!zone) return new Date(ms).getTimezoneOffset()
  const wall = new Intl.DateTimeFormat('sv-SE', { timeZone: zone, dateStyle: 'short', timeStyle: 'medium' }).format(ms)
  return Math.round((ms - Date.parse(wall.replace(' ', 'T') + 'Z')) / 60e3)
}
