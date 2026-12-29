// The console's only door to the server: JSON over /api with the session cookie.
import { reactive } from 'vue'
import { serverText } from './i18n'

// session.account is null when signed out; ready turns true after the first check. setup: this machine is a new one.
export const session = reactive({ account: null, ready: false, setup: false })
export const canChange = () => session.account?.role === 'admin'

// what the server wants to be sure of before it saves; App.vue asks, and answers with true or false
export const question = reactive({ text: '', answer: null })

export class ApiError extends Error {
  constructor(message, status, issues = []) {
    super(message)
    this.status = status
    this.issues = issues
  }
}

// limit: milliseconds after which no answer is expected any more
export async function api(method, path, body, background = false, limit = 0) {
  let r
  try {
    r = await fetch('/api' + path, {
      method,
      headers: {
        'X-Requested-With': 'brickgate',
        ...(background && { 'X-Background': '1' }),
        ...(body !== undefined && { 'Content-Type': 'application/json' }),
      },
      body: body === undefined ? undefined : JSON.stringify(body),
      signal: limit ? AbortSignal.timeout(limit) : undefined,
    })
  } catch {
    throw new ApiError(serverText('the server did not answer'), 0)
  }
  if (r.status === 204) return null
  const data = (r.headers.get('Content-Type') || '').includes('json') ? await r.json() : null
  if (r.ok) return data ?? r.blob() // a file
  if (r.status === 401) session.account = null // ended: back to sign-in
  if (data?.need === 'setup') session.setup = true
  if (r.status === 428) {
    const text = serverText(data.detail)
    const go = await new Promise((answer) => Object.assign(question, { text, answer }))
    if (go) return api(method, `${path}${path.includes('?') ? '&' : '?'}leave=true`, body, background)
    throw new ApiError(text, 428)
  }
  const issues = (data?.issues || []).map((i) => ({ ...i, message: serverText(i.message) }))
  throw Object.assign(new ApiError(serverText(data?.detail || data?.title || r.statusText), r.status, issues), { need: data?.need })
}

// download gives a file to the browser.
export function download(blob, name) {
  const url = URL.createObjectURL(blob)
  Object.assign(document.createElement('a'), { href: url, download: name }).click()
  setTimeout(() => URL.revokeObjectURL(url), 60000)
}

// config is the whole configuration: lists, forms and names of references work on it without other requests.
export const config = reactive({
  loaded: false,
  revision: {},
  objects: [],
  automatic: [],
  predefined: [],
  warnings: [],
  waiting: null,
  applied: true,
  time_zone: '', // of the firewall
  periods: {},
})

// background: nobody asked for it, so it does not keep the session open
export async function loadConfig(background = false) {
  Object.assign(config, await api('GET', '/config', undefined, background), { loaded: true })
  config.warnings ||= []
  const next = Object.values(config.periods).flatMap((p) => p.changes_in || [])
  if (next.length) refresh(Math.min(...next))
}

// the state of the periods is asked for again when one starts or ends, by the clock of the firewall
let turn
function refresh(seconds) {
  clearTimeout(turn)
  turn = setTimeout(() => session.account && loadConfig(true).catch(() => refresh(30)), Math.min(seconds, 86400) * 1000)
}

export async function checkSession() {
  try {
    session.account = await api('GET', '/session')
  } catch {
    session.account = null
  }
  session.ready = true
}

// byId finds an object of any origin; automatic definitions have only a name.
export const byId = (id) => [config.objects, config.predefined, config.automatic].map((l) => l.find((o) => o.id === id)).find(Boolean)
export const nameOf = (id) => byId(id)?.name || id
