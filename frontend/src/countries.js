import { shallowRef } from 'vue'
import { lang } from './i18n'

// countryName is the name in the language of the console; a code without one stays as it is
export const countryName = (code) => (code ? new Intl.DisplayNames([lang.value], { type: 'region', fallback: 'code' }).of(code) : '')

// flags are the drawings by code, fetched when the first is shown
export const flags = shallowRef(null)
export const loadFlags = async () => (flags.value ??= await import('country-flag-icons/string/3x2'))
