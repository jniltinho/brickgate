<script setup>
import { Languages, Palette } from 'lucide-vue-next'
import { lang, languages, setLang, t } from '../i18n'
import { setTheme, theme, themes } from '../themes'
import IconMenu from './IconMenu.vue'
</script>

<template>
  <IconMenu
    :label="t('Language')"
    :icon="Languages"
    :options="languages.map(([id, name]) => ({ id, name }))"
    :value="lang"
    @choose="setLang"
  />
  <IconMenu :label="t('Theme')" :icon="Palette" :options="themes.map((x) => ({ ...x, swatch: true }))" :value="theme" @choose="setTheme" />
</template>
