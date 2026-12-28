// The wall of the first page: a rule can be changed, and goes back unless it is kept, as in the firewall.
const wall = document.querySelector('.wall')
if (wall) {
  const box = document.querySelector('.keep')
  const say = box.querySelector('p')
  const keep = box.querySelector('button')
  const words = box.dataset
  let undo
  let timer

  const paint = (li, button) => {
    const allow = li.classList.contains('allow')
    button.textContent = allow ? words.allow : words.drop
    button.setAttribute('aria-pressed', allow)
  }
  const end = (text) => {
    clearInterval(timer)
    undo = null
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
      if (undo === turn) return turn(), end(words.start) // taken back by hand
      undo?.() // one change waits at a time
      clearInterval(timer)
      turn()
      undo = turn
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
