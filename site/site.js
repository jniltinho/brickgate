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
