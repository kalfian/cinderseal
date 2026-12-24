// Plays the film at the top of the page. Without this file the page shows the poster with the browser's own controls,
// and the film in words below it.
//
// The film starts by itself only while it can be seen, and never for people who asked for less motion or less data.
// It stops by itself when it leaves the screen, and stays stopped once someone has paused it.
document.documentElement.classList.add('js')

addEventListener('DOMContentLoaded', () => {
  const figure = document.getElementById('demo')
  if (!figure) return
  const calm = matchMedia('(prefers-reduced-motion: reduce)')
  const saving = navigator.connection && navigator.connection.saveData
  const parts = [...figure.querySelectorAll('.film-parts button')]
  // Two cuts are in the page and CSS shows one. The hidden one has preload="none" and is never started.
  const film = () => [...figure.querySelectorAll('video')].find((video) => video.offsetParent !== null)

  let visible = false
  let ours = false // the page paused it, not the visitor
  let hands = false // the visitor has used the controls

  function mark() {
    const video = film()
    if (!video) return
    for (const part of parts) {
      const from = Number(part.dataset.at)
      const until = Number(part.dataset.until)
      const now = video.currentTime
      const current = now >= from && now < until && (now > 0 || !video.paused)
      if (current) part.setAttribute('aria-current', 'true')
      else part.removeAttribute('aria-current')
      part.style.setProperty('--done', Math.min(1, Math.max(0, (now - from) / (until - from))))
    }
  }

  function play(video) {
    ours = false
    // A browser may refuse to start a film. Then the poster and the controls stay, which is fine.
    const started = video.play()
    if (started) started.catch(() => {})
  }

  // Until the film has started, its own controls would show a spinner over the poster in Chromium, although nothing
  // loads. So the poster gets one clear button, and the controls come back with the first frame.
  const screen = figure.querySelector('.film-screen')
  const start = document.createElement('button')
  start.type = 'button'
  start.className = 'film-play'
  start.textContent = figure.dataset.play
  start.addEventListener('click', () => {
    const video = film()
    if (!video) return
    hands = true
    // The controls first: without them the film cannot take the focus that this button is about to lose.
    video.controls = true
    play(video)
    video.focus()
  })
  screen.append(start)

  for (const video of figure.querySelectorAll('video')) {
    video.controls = false
    video.addEventListener('play', () => {
      video.controls = true
      start.hidden = true
    })
    video.addEventListener('timeupdate', mark)
    video.addEventListener('seeked', mark)
    video.addEventListener('pause', () => {
      if (!ours && !video.ended) hands = true
    })
    video.addEventListener('play', () => {
      // Only one cut plays, also after the window was resized across the breakpoint.
      for (const other of figure.querySelectorAll('video')) if (other !== video) other.pause()
    })
  }

  parts.forEach((part) =>
    part.addEventListener('click', () => {
      const video = film()
      if (!video) return
      hands = true
      const go = () => {
        video.currentTime = Number(part.dataset.at)
        play(video)
      }
      if (video.readyState >= 1) go()
      else {
        video.addEventListener('loadedmetadata', go, { once: true })
        video.load()
      }
    }),
  )

  new IntersectionObserver(
    ([entry]) => {
      visible = entry.isIntersecting
      const video = film()
      if (!video || hands) return
      if (!visible) {
        if (!video.paused) {
          ours = true
          video.pause()
        }
      } else if (!calm.matches && !saving && !video.ended) play(video)
    },
    { threshold: 0.3 },
  ).observe(figure.querySelector('.film-screen'))

  calm.addEventListener('change', () => {
    const video = film()
    if (calm.matches && video && !hands) {
      ours = true
      video.pause()
    }
  })
})
