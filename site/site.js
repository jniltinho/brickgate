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

// The pictures of the console pass by themselves, and wait while somebody is at them.
const gallery = document.querySelector('.gallery')
if (gallery) {
  const slides = [...gallery.children]
  const calm = matchMedia('(prefers-reduced-motion: reduce)')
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
