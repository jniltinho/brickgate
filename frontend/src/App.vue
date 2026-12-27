<script setup>
import { setTheme, theme, themes } from './themes'
</script>

<template>
  <div class="flex h-screen flex-col">
    <header class="bar on-bar flex h-16 flex-none items-center justify-between border-b border-line bg-header px-6 text-on-header">
      <div class="flex items-center gap-3 text-2xl">
        <img src="/favicon.svg" alt="" class="h-9 w-9" />
        <b>go-astaro</b>
      </div>
      <label class="flex items-center gap-2">
        Theme
        <select class="field" :value="theme" @change="setTheme($event.target.value)">
          <option v-for="t in themes" :key="t.id" :value="t.id">{{ t.name }}</option>
        </select>
      </label>
    </header>
    <div class="flex min-h-0 flex-1">
      <nav aria-label="Main menu" class="w-60 flex-none border-r border-line bg-nav text-on-nav">
        <a href="/" aria-current="page" class="block border-l-4 border-header-bar bg-nav-active px-3 py-2 font-semibold text-on-nav-active"
          >Dashboard</a
        >
      </nav>
      <main class="flex-1 overflow-auto p-4">
        <section class="section">
          <h1 class="section-title">Dashboard</h1>
          <p class="p-4">The console is running. The firewall features are not implemented yet.</p>
        </section>
      </main>
    </div>
  </div>
</template>
