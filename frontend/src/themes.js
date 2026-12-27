// The themes of the console. Each one is a file in themes/ that gives a value to every role of the contract
// (themes/contract.css); adding a theme is adding its file, its @import in style.css and its line here.
// surface is the style of the theme: flat (solid fills, one-pixel lines) or volume (bevels, gradients, shadows).
import { ref } from 'vue'

export const themes = [
  { id: 'classic', name: 'Classic', scheme: 'light', surface: 'volume' },
  { id: 'admanager', name: 'ADManager', scheme: 'light', surface: 'volume' },
  { id: 'steel', name: 'Steel', scheme: 'light', surface: 'flat' },
  { id: 'graphite', name: 'Graphite', scheme: 'dark', surface: 'flat' },
  { id: 'tape', name: 'Tape', scheme: 'dark', surface: 'flat' },
  { id: 'high-contrast', name: 'High contrast', scheme: 'dark', surface: 'flat' },
  { id: 'windows-xp', name: 'Windows XP', scheme: 'light', surface: 'volume' },
  { id: 'windows-98', name: 'Windows 98', scheme: 'light', surface: 'volume' },
  { id: 'macos', name: 'Mac OS', scheme: 'light', surface: 'flat' },
  { id: 'macos-dark', name: 'Mac OS Dark', scheme: 'dark', surface: 'flat' },
  { id: 'matrix', name: 'Matrix', scheme: 'dark', surface: 'flat' },
]
export const surfaces = ['flat', 'volume']

const KEY = 'go-astaro.theme'

// until the user picks one
export const firstTheme = 'classic'

function stored(key) {
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}
function store(key, value) {
  try {
    localStorage.setItem(key, value)
  } catch {
    // private window: the choice lasts until reload
  }
}

const known = (id) => themes.some((t) => t.id === id)
const saved = stored(KEY)
export const theme = ref(known(saved) ? saved : firstTheme)

// runs when this module is imported (main.js, before the app mounts): the first paint is already in the theme
function apply() {
  const el = globalThis.document?.documentElement
  if (!el) return
  const { id, surface, scheme } = themes.find((t) => t.id === theme.value)
  el.dataset.theme = id
  el.dataset.surface = surface
  el.style.colorScheme = scheme
}
apply()

export function setTheme(id) {
  if (!known(id)) return
  theme.value = id
  apply()
  store(KEY, id)
}
