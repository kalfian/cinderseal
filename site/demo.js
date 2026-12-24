// Plays the demo at the top of the page. Every state is a function of the time in a chapter, so pause, replay and
// choosing a chapter only change that time. Without this file the page shows the finished chapters one after another.
document.documentElement.classList.add('player')

addEventListener('DOMContentLoaded', () => {
  const demo = document.getElementById('demo')
  const calm = matchMedia('(prefers-reduced-motion: reduce)')
  const play = document.getElementById('demo-play')
  const clock = document.getElementById('demo-clock')
  const tabs = [...demo.querySelectorAll('.chapters button')]
  const chapters = [...demo.querySelectorAll('.chapter')].map((element) => ({
    element,
    length: Number(element.dataset.length),
    // data-show="from until", in milliseconds
    cues: [...element.querySelectorAll('[data-show]')].map((cue) => {
      const [from, until = Infinity] = cue.dataset.show.split(' ').map(Number)
      return { cue, from, until }
    }),
    // data-type="from duration": the text is always there and becomes visible letter by letter, so nothing moves
    typed: [...element.querySelectorAll('[data-type]')].map((box) => {
      const [from, duration] = box.dataset.type.split(' ').map(Number)
      const text = box.textContent
      const seen = document.createElement('span')
      const rest = document.createElement('span')
      seen.className = 'seen'
      rest.className = 'rest'
      rest.textContent = text
      box.replaceChildren(seen, rest)
      return { box, text, seen, rest, from, duration, count: -1 }
    }),
  }))
  const total = chapters.reduce((sum, chapter) => sum + chapter.length, 0)
  const seconds = (ms) => `0:${String(Math.round(ms / 1000)).padStart(2, '0')}`

  let current = 0
  let time = 0
  let playing = false
  let touched = false
  let visible = false
  let last = 0

  function draw() {
    const chapter = chapters[current]
    chapters.forEach(({ element }, i) => element.classList.toggle('is-current', i === current))
    for (const { cue, from, until } of chapter.cues) cue.classList.toggle('is-on', time >= from && time < until)
    for (const line of chapter.typed) {
      const part = Math.min(1, Math.max(0, (time - line.from) / line.duration))
      const count = Math.round(part * line.text.length)
      line.box.classList.toggle('is-typing', part > 0 && part < 1)
      if (count === line.count) continue
      line.count = count
      line.seen.textContent = line.text.slice(0, count)
      line.rest.textContent = line.text.slice(count)
    }
    tabs.forEach((tab, i) => {
      if (i === current) tab.setAttribute('aria-current', 'true')
      else tab.removeAttribute('aria-current')
      tab.style.setProperty('--done', i < current ? 1 : i > current ? 0 : time / chapter.length)
    })
    const before = chapters.slice(0, current).reduce((sum, { length }) => sum + length, 0)
    clock.textContent = `${seconds(before + time)} / ${seconds(total)}`
    play.textContent = playing ? 'Pause' : 'Play'
    play.classList.toggle('is-playing', playing)
  }

  function tick(now) {
    if (!playing) return
    // A tab in the background gets no frames. Do not jump ahead when it comes back.
    time += Math.min(now - last, 100)
    last = now
    if (time >= chapters[current].length) {
      if (current < chapters.length - 1) {
        current++
        time = 0
      } else {
        time = chapters[current].length
        playing = false
      }
    }
    draw()
    requestAnimationFrame(tick)
  }

  function start() {
    if (playing) return
    playing = true
    last = performance.now()
    draw()
    requestAnimationFrame(tick)
  }

  function stop() {
    playing = false
    draw()
  }

  function go(chapter) {
    current = chapter
    time = 0
  }

  play.addEventListener('click', () => {
    touched = true
    if (playing) return stop()
    const over = time >= chapters[current].length
    if (over) go(current < chapters.length - 1 ? current + 1 : 0)
    start()
  })
  document.getElementById('demo-replay').addEventListener('click', () => {
    touched = true
    go(0)
    start()
  })
  tabs.forEach((tab, i) =>
    tab.addEventListener('click', () => {
      touched = true
      go(i)
      if (calm.matches) {
        time = chapters[i].length
        stop()
      } else {
        start()
        draw()
      }
    }),
  )
  calm.addEventListener('change', () => {
    if (calm.matches) stop()
  })

  // Plays by itself while it can be seen, until someone uses the controls or it has ended once.
  new IntersectionObserver(
    ([entry]) => {
      visible = entry.isIntersecting
      if (touched || calm.matches) return
      if (!visible) stop()
      else if (current < chapters.length - 1 || time < chapters[current].length) start()
    },
    { threshold: 0.2 },
  ).observe(demo.querySelector('.stage'))

  if (calm.matches) time = chapters[0].length
  draw()
})
