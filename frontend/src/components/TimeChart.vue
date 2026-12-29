<script setup>
// Lines over time, with the same values as a table. A part without a measure is a gap.
import { computed, onBeforeUnmount, onMounted, ref, useTemplateRef, watch } from 'vue'
import { Chart, Filler, LinearScale, LineController, LineElement, PointElement, Tooltip } from 'chart.js'
import { Table2 } from 'lucide-vue-next'
import { lang, locale, offset, t, when } from '../i18n'
import { theme, themes } from '../themes'

Chart.register(Filler, LinearScale, LineController, LineElement, PointElement, Tooltip)

// series: [{ label, values }], at the times of the chart; format writes a value; of tells
// which view it is: another one rises again, and the next values of the same view stand still; zone is that of the times
const props = defineProps({ of: String, title: String, times: Array, series: Array, format: Function, max: Number, zone: String })
const table = ref(false)
const canvas = useTemplateRef('canvas')
let chart, drawn
const still = matchMedia('(prefers-reduced-motion: reduce)')

// checked for colour blindness and contrast on the fields of the light and of the dark themes
const palettes = {
  brickgate: ['#00856a', '#e0452c'],
  'brickgate-black': ['#12a384', '#ee5a42'],
  light: ['#257de0', '#f47230'],
  dark: ['#338ced', '#e76624'],
}
const colors = computed(() => palettes[theme.value] || palettes[themes.find((x) => x.id === theme.value).scheme])
const clock = (ms) => {
  const long = props.times.length && props.times.at(-1) - props.times[0] > 2 * 24 * 3600e3
  const parts = long ? { weekday: 'short', day: '2-digit' } : { hour: '2-digit', minute: '2-digit' }
  return new Intl.DateTimeFormat(locale(), { ...parts, timeZone: props.zone || undefined }).format(ms)
}

// from left to right, in 0.7 s whatever the number of points
const rise = {
  duration: 500,
  easing: 'easeOutCubic',
  delay: (c) => (c.type === 'data' ? (c.dataIndex / c.dataset.data.length) * 200 : 0),
}
const none = { animation: { duration: 0, delay: 0 } }
function draw() {
  if (!canvas.value) return
  if (drawn !== props.of) chart = void chart?.destroy()
  drawn = props.of
  const css = getComputedStyle(document.documentElement)
  const color = (name) => css.getPropertyValue(`--color-${name}`).trim()
  const size = parseFloat(css.fontSize) * 0.85
  Chart.defaults.font = { ...Chart.defaults.font, family: css.getPropertyValue('--font-sans'), size }
  const data = {
    datasets: props.series.map((s, i) => ({
      label: s.label,
      data: s.values.map((y, j) => ({ x: props.times[j], y })),
      borderColor: colors.value[i],
      backgroundColor: colors.value[i] + '1f',
      borderWidth: 2,
      borderDash: i ? [6, 3] : [],
      fill: props.series.length === 1 || i === 0,
      pointRadius: (c) => (alone(c) ? 2 : 0),
      pointHoverRadius: 4,
      pointBackgroundColor: colors.value[i],
      tension: 0,
    })),
  }
  const [min, last] = [props.times[0], props.times.at(-1)]
  const options = {
    animation: chart || still.matches ? false : rise,
    transitions: { active: none, resize: none },
    maintainAspectRatio: false,
    interaction: { mode: 'index', intersect: false },
    scales: {
      x: {
        type: 'linear',
        min,
        max: last,
        grid: { display: false },
        border: { color: color('line-strong') },
        ticks: { color: color('fg-muted'), maxTicksLimit: 8, maxRotation: 0, callback: clock },
        afterBuildTicks: (axis) => {
          const step = [5, 10, 30, 60, 180, 360, 1440, 2880, 7200].map((m) => m * 60e3).find((s) => (last - min) / s <= 8) || 7200 * 60e3
          const zone = offset(min, props.zone) * 60e3
          const ticks = []
          for (let x = Math.ceil((min - zone) / step) * step + zone; x <= last; x += step) ticks.push({ value: x })
          axis.ticks = ticks
        },
      },
      y: {
        min: 0,
        max: props.max,
        suggestedMax: 1,
        grid: { color: color('line') },
        border: { display: false },
        ticks: { color: color('fg-muted'), maxTicksLimit: 5, callback: (y) => props.format(y) },
      },
    },
    plugins: {
      tooltip: {
        animation: false,
        backgroundColor: color('surface'),
        borderColor: color('line-strong'),
        borderWidth: 1,
        titleColor: color('fg-strong'),
        bodyColor: color('fg'),
        cornerRadius: 2,
        callbacks: {
          title: (items) => when(items[0].parsed.x, props.zone),
          label: (c) => ` ${c.dataset.label}: ${props.format(c.parsed.y)}`,
        },
      },
    },
  }
  if (chart) {
    chart.data = data
    chart.options = options
    chart.update('none')
  } else chart = new Chart(canvas.value, { type: 'line', data, options })
}
// a measure between two gaps would be invisible as a line
function alone(c) {
  const at = (i) => c.dataset.data[i]?.y ?? null
  return at(c.dataIndex) !== null && at(c.dataIndex - 1) === null && at(c.dataIndex + 1) === null
}
const rows = computed(() =>
  props.times.map((at, i) => ({ at, values: props.series.map((s) => s.values[i]) })).filter((r) => r.values.some((v) => v !== null)),
)

onMounted(draw)
watch([() => props.series, theme, lang, table], draw, { flush: 'post' })
watch(table, (on) => on && (chart?.destroy(), (chart = null)), { flush: 'pre' })
onBeforeUnmount(() => chart?.destroy())
</script>

<template>
  <section class="section flex min-h-0 flex-col">
    <header class="section-title flex items-center gap-4">
      <h2>{{ title }}</h2>
      <ul v-if="series.length > 1" class="flex gap-3 font-normal">
        <li v-for="(s, i) in series" :key="s.label" class="flex items-center gap-1.5">
          <svg width="20" height="4" aria-hidden="true">
            <path d="M0 2h20" :stroke="colors[i]" stroke-width="3" :stroke-dasharray="i ? '6 3' : ''" />
          </svg>
          {{ s.label }}
        </li>
      </ul>
      <slot />
      <button
        type="button"
        class="ml-auto"
        :aria-pressed="table"
        :title="t('Show as a table')"
        :aria-label="t('Show as a table')"
        @click="table = !table"
      >
        <Table2 class="size-4" />
      </button>
    </header>
    <div v-if="table" class="min-h-0 flex-1 overflow-auto">
      <table class="list">
        <thead>
          <tr>
            <th>{{ t('Date') }}</th>
            <th v-for="s in series" :key="s.label">{{ s.label }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="r in rows.toReversed()" :key="r.at">
            <td>{{ when(r.at, zone) }}</td>
            <td v-for="(v, i) in r.values" :key="i">{{ v === null ? '—' : format(v) }}</td>
          </tr>
        </tbody>
      </table>
    </div>
    <div v-else class="relative min-h-0 flex-1 bg-field p-2">
      <canvas ref="canvas" role="img" :aria-label="t('{name}: the same values are in the table', { name: title })" />
      <p v-if="!rows.length" class="absolute inset-0 grid place-content-center text-fg-muted">{{ t('No measure in this period yet.') }}</p>
    </div>
  </section>
</template>
