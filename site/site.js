// The wall of the first page. As in the firewall, only the change that cuts the visitor off waits for a confirmation.
const wall = document.querySelector('.wall')
if (wall) {
  const box = document.querySelector('.keep')
  const say = box.querySelector('p')
  const keep = box.querySelector('button')
  const words = box.dataset
  let waiting = false
  let timer

  const paint = (li, button) => {
    const allow = li.classList.contains('allow')
    button.textContent = allow ? words.allow : words.drop
    button.setAttribute('aria-pressed', allow)
  }
  const end = (text) => {
    clearInterval(timer)
    waiting = false
    keep.hidden = true
    box.classList.remove('waiting')
    say.textContent = text
  }
  keep.addEventListener('click', () => end(words.kept))

  for (const li of wall.querySelectorAll('li:not(.fixed)')) {
    const button = document.createElement('button')
    button.type = 'button'
    button.setAttribute('aria-label', li.querySelector('b').textContent)
    li.querySelector('div').append(button)
    const turn = () => {
      li.classList.toggle('allow')
      li.classList.toggle('drop')
      paint(li, button)
    }
    paint(li, button)
    button.addEventListener('click', () => {
      turn()
      if (!li.classList.contains('own')) {
        if (!waiting) say.textContent = words.kept
        return
      }
      if (li.classList.contains('allow')) return end(words.kept) // access is back by hand
      waiting = true
      let n = 8
      const count = () => (say.textContent = words.ask.replace('{n}', n))
      count()
      keep.hidden = false
      box.classList.remove('waiting')
      void box.offsetWidth // the bar starts again
      box.classList.add('waiting')
      timer = setInterval(() => {
        if (--n) return count()
        turn()
        end(words.back)
      }, 1000)
    })
  }
  say.textContent = words.start
}

// The pictures of the console: they pass by themselves until somebody takes over.
const gallery = document.querySelector('.gallery')
if (gallery) {
  const slides = [...gallery.children]
  const calm = matchMedia('(prefers-reduced-motion: reduce)')
  let now = 0
  let hold = false
  let seen = false

  const button = (kind, label, act) => {
    const b = document.createElement('button')
    b.type = 'button'
    b.className = kind
    b.setAttribute('aria-label', label)
    b.addEventListener('click', () => {
      stop()
      act()
    })
    return b
  }
  const show = (i) => {
    const s = slides[(i + slides.length) % slides.length]
    gallery.scrollTo({ left: s.offsetLeft - gallery.offsetLeft - (gallery.clientWidth - s.offsetWidth) / 2, behavior: calm.matches ? 'auto' : 'smooth' })
  }
  const arrow = (label, step, path) => {
    const b = button('arrow', label, () => show(now + step))
    b.innerHTML = `<svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5" aria-hidden="true"><path d="${path}"/></svg>`
    return b
  }
  const marks = slides.map((s, i) => button('mark', s.querySelector('figcaption').textContent, () => show(i)))
  const steer = document.createElement('div')
  steer.className = 'steer'
  steer.append(arrow(gallery.dataset.previous, -1, 'M15 5l-7 7 7 7'), ...marks, arrow(gallery.dataset.next, 1, 'M9 5l7 7-7 7'))
  gallery.after(steer)
  gallery.classList.add('moves')

  const look = () => {
    const middle = gallery.scrollLeft + gallery.clientWidth / 2
    const far = slides.map((s) => Math.abs(s.offsetLeft - gallery.offsetLeft + s.offsetWidth / 2 - middle))
    now = far.indexOf(Math.min(...far))
    slides.forEach((s, i) => s.classList.toggle('now', i === now))
    marks.forEach((m, i) => (i === now ? m.setAttribute('aria-current', 'true') : m.removeAttribute('aria-current')))
  }
  gallery.addEventListener('scroll', look, { passive: true })
  addEventListener('resize', look)
  look()

  const timer = setInterval(() => seen && !hold && !document.hidden && !calm.matches && show(now + 1), 5000)
  const stop = () => clearInterval(timer)
  slides.forEach((s, i) =>
    s.addEventListener('click', () => {
      stop()
      if (i !== now) show(i)
    }),
  )
  gallery.addEventListener('keydown', (e) => {
    const step = { ArrowLeft: -1, ArrowRight: 1 }[e.key]
    if (!step) return
    e.preventDefault()
    stop()
    show(now + step)
  })
  for (const e of ['wheel', 'touchstart']) gallery.addEventListener(e, stop, { passive: true })
  for (const e of [gallery, steer]) {
    e.addEventListener('pointerenter', () => (hold = true))
    e.addEventListener('pointerleave', () => (hold = false))
    e.addEventListener('focusin', stop)
  }
  new IntersectionObserver(([e]) => (seen = e.isIntersecting), { threshold: 0.5 }).observe(gallery)
}
