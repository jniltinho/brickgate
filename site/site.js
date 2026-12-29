const calm = matchMedia('(prefers-reduced-motion: reduce)')
const rem = () => parseFloat(getComputedStyle(document.documentElement).fontSize)

// The wall behind the first page: square blocks, and packets that run in the mortar until a block stops them.
const wall = document.querySelector('.blocks')
if (wall) {
  const front = wall.getContext('2d')
  const still = document.createElement('canvas') // the wall at rest, drawn once for each size
  const back = still.getContext('2d')
  const css = (name) => getComputedStyle(document.body).getPropertyValue(name).trim()
  const colour = css('--brick').split(',').map(Number)
  const chance = (i, j) => {
    const n = Math.sin(i * 127.1 + j * 311.7) * 43758.5
    return n - Math.floor(n)
  }
  const light = (i, j) => 0.82 + chance(i, j) * 0.36
  let side, unit, width, height
  let packets = []
  let hits = []
  const left = (i, j) => i * side - (j & 1 ? side / 2 : 0)

  const block = (to, x, y, l) => {
    const s = side - 4 * unit
    const shade = (m) => `rgb(${colour.map((c) => Math.min(255, c * m + (m > 1 ? 18 * (m - 1) : 0)) | 0)})`
    for (const [m, ...box] of [
      [l, x, y, s, s],
      [l * 1.32, x, y, s, 4 * unit],
      [l * 1.32, x, y, 4 * unit, s],
      [l * 0.62, x, y + s - 5 * unit, s, 5 * unit],
      [l * 0.62, x + s - 5 * unit, y, 5 * unit, s],
    ]) {
      to.fillStyle = shade(m)
      to.fillRect(...box)
    }
  }
  const paint = () => {
    front.drawImage(still, 0, 0, width, height)
    for (const h of hits) block(front, h.x, h.y, h.l + h.a * 1.1)
    for (const p of packets) {
      const tail = front.createLinearGradient(p.x, 0, p.x + 130 * unit, 0)
      tail.addColorStop(0, css('--spark'))
      tail.addColorStop(1, 'transparent')
      front.fillStyle = tail
      front.fillRect(p.x, p.y, 130 * unit, 4 * unit)
      front.fillStyle = '#fff'
      front.fillRect(p.x - 3 * unit, p.y - 3 * unit, 10 * unit, 10 * unit)
    }
  }
  const size = () => {
    const sharp = Math.min(2, devicePixelRatio || 1)
    side = Math.round(4.5 * rem())
    unit = side / 72
    width = wall.clientWidth
    height = wall.clientHeight
    for (const c of [wall, still]) {
      c.width = width * sharp
      c.height = height * sharp
      c.getContext('2d').setTransform(sharp, 0, 0, sharp, 0, 0)
    }
    back.fillStyle = css('--mortar')
    back.fillRect(0, 0, width, height)
    for (let j = 0; j * side < height; j++) for (let i = 0; i * side < width + side; i++) block(back, left(i, j), j * side, light(i, j))
    packets = []
    hits = []
    paint()
  }

  let seen = false
  let last = 0
  let next = 0
  const tick = (now) => {
    if (!seen) return
    requestAnimationFrame(tick)
    if (now - last < 30) return
    const step = Math.min(60, now - last)
    const moving = packets.length + hits.length
    last = now
    if (document.body.classList.contains('calm')) return
    if (now > next && packets.length < 4) {
      next = now + 500 + Math.random() * 900
      const j = 1 + Math.floor(Math.random() * (height / side - 1))
      const i = Math.floor((width / side) * (0.45 + Math.random() * 0.5))
      packets.push({ x: width + 20, y: j * side - 4 * unit, i, j, end: left(i, j) + side / 2 })
    }
    packets = packets.filter((p) => {
      p.x -= step * 0.75 * unit
      if (p.x > p.end) return true
      hits.push({ x: left(p.i, p.j), y: p.j * side, l: light(p.i, p.j), a: 1 })
      return false
    })
    hits = hits.filter((h) => (h.a -= step / 1100) > 0)
    if (moving || packets.length) paint()
  }
  new ResizeObserver(size).observe(wall)
  if (!calm.matches) {
    new IntersectionObserver(([e]) => {
      if (e.isIntersecting && !seen) requestAnimationFrame(tick)
      seen = e.isIntersecting
    }).observe(wall)
  }
}

// The machine: a port or a place lights its cable, and the display says what the firewall does there.
const net = document.querySelector('.net')
if (net) {
  const screen = net.querySelector('.lcd')
  const ports = [...net.querySelectorAll('.ports button')]
  const places = [...net.querySelectorAll('.places button')]
  const cables = net.querySelector('.cables')
  const pause = net.querySelector('.pause')
  const words = [pause.textContent, pause.dataset.play]

  const show = (port) => {
    const { at, say, now } = port.dataset
    for (const b of [...ports, ...places]) b.setAttribute('aria-pressed', b.dataset.at === at)
    for (const g of cables.children) g.classList.toggle('on', g.dataset.at === at)
    ;[port.textContent, say, now].forEach((text, i) => (screen.children[i].textContent = text))
  }
  // each cable leaves its port and turns at its own height, so none crosses another
  const draw = () => {
    const z = rem() / 16
    const o = net.getBoundingClientRect()
    const floor = net.querySelector('.unit').getBoundingClientRect().bottom - o.top + 34 * z
    const ends = ports.map((port, i) => {
      const p = port.querySelector('span').getBoundingClientRect()
      const q = places[i].getBoundingClientRect()
      return { at: port.dataset.at, x: p.left + p.width / 2 - o.left, y: p.top + p.height * 0.62 - o.top, X: q.left + q.width / 2 - o.left, Y: q.top - o.top }
    })
    const before = ends.filter((e) => e.X < e.x).length
    cables.innerHTML = ends
      .map((e, i) => {
        const turn = floor + (i < before ? i : ends.length - 1 - i) * 17 * z
        const d = Math.abs(e.X - e.x) < 16 * z ? `M${e.x} ${e.y}V${e.Y}` : `M${e.x} ${e.y}V${turn}H${e.X}V${e.Y}`
        const kind = { internet: 'in', away: 'vpn in', branch: 'vpn in' }[e.at] || ''
        return `<g data-at="${e.at}" class="${kind}">${['s', 'c', 'h', 'f'].map((c) => `<path class="${c}" d="${d}"/>`).join('')}</g>`
      })
      .join('')
    show(ports.find((b) => b.getAttribute('aria-pressed') === 'true') || ports[0])
  }
  screen.setAttribute('aria-live', 'off') // it speaks only when somebody chooses
  draw()
  new ResizeObserver(draw).observe(net)
  document.fonts.ready.then(draw)

  let n = 1
  const round = calm.matches ? 0 : setInterval(() => (show(ports[n % ports.length]), n++ >= ports.length && clearInterval(round)), 3600)
  for (const list of [ports, places]) {
    list.forEach((b, i) =>
      b.addEventListener('click', () => {
        clearInterval(round)
        screen.setAttribute('aria-live', 'polite')
        show(ports[i])
      }),
    )
  }
  pause.addEventListener('click', () => {
    clearInterval(round)
    pause.textContent = words[+document.body.classList.toggle('calm')]
  })
}

// The map beside the text follows the place that is being read.
const map = document.querySelector('.stick .map')
if (map) {
  const stops = [...document.querySelectorAll('.story article')]
  const look = new IntersectionObserver(
    (list) => {
      for (const e of list.filter((e) => e.isIntersecting)) {
        stops.forEach((s) => s.classList.toggle('on', s === e.target))
        map.setAttribute('class', `map at-${e.target.dataset.at}`)
      }
    },
    { rootMargin: '-45% 0px -50% 0px' },
  )
  stops.forEach((s) => look.observe(s))
}

// As in the firewall, the change that cuts the visitor off waits for a confirmation.
const demo = document.querySelector('.demo')
if (demo) {
  const say = demo.querySelector('.say')
  const button = demo.querySelector('button')
  const { ask, back, kept, confirm } = demo.dataset
  const start = button.textContent
  let timer

  const end = (text) => {
    clearInterval(timer)
    timer = 0
    demo.classList.remove('wait')
    say.textContent = text
    button.textContent = start
  }
  button.addEventListener('click', () => {
    if (timer) return end(kept)
    let n = 8
    const count = () => (say.textContent = ask.replace('{n}', n))
    count()
    button.textContent = confirm
    demo.classList.add('wait')
    timer = setInterval(() => (--n ? count() : end(back)), 1000)
  })
}

// The pictures of the console pass by themselves, and wait while somebody is at them.
const gallery = document.querySelector('.gallery')
if (gallery) {
  const slides = [...gallery.children]
  const steer = document.createElement('div')
  let now = 0
  let seen = false
  let timer

  const show = (i) => gallery.scrollTo({ left: slides[(i + slides.length) % slides.length].offsetLeft - slides[0].offsetLeft, behavior: calm.matches ? 'auto' : 'smooth' })
  const busy = () => document.hidden || calm.matches || [gallery, steer].some((e) => e.matches(':hover') || e.querySelector(':focus-visible') || e.matches(':focus-visible'))
  const wait = () => {
    clearInterval(timer)
    timer = setInterval(() => seen && !busy() && show(now + 1), 5000)
  }
  const marks = slides.map((s, i) => {
    const b = document.createElement('button')
    b.type = 'button'
    b.setAttribute('aria-label', s.querySelector('figcaption').textContent)
    b.addEventListener('click', () => show(i))
    return b
  })
  steer.className = 'steer'
  steer.append(...marks)
  gallery.after(steer)

  const look = () => {
    now = Math.round(gallery.scrollLeft / (slides[1].offsetLeft - slides[0].offsetLeft))
    marks.forEach((m, i) => (i === now ? m.setAttribute('aria-current', 'true') : m.removeAttribute('aria-current')))
    wait() // each picture has its whole time, whoever brought it
  }
  gallery.addEventListener('scroll', look, { passive: true })
  gallery.addEventListener('keydown', (e) => {
    const step = { ArrowLeft: -1, ArrowRight: 1 }[e.key]
    if (!step) return
    e.preventDefault()
    show(now + step)
  })
  new IntersectionObserver(([e]) => (seen = e.isIntersecting), { threshold: 0.5 }).observe(gallery)
  look()
}
