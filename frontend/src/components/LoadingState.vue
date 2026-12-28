<script setup>
// In the place of what is still on its way; a fast answer never shows it.
import { LoaderCircle } from 'lucide-vue-next'
import { t } from '../i18n'
</script>

<template>
  <p class="loading" role="status"><LoaderCircle class="size-6 motion-safe:animate-spin" aria-hidden="true" />{{ t('Loading…') }}</p>
</template>
