// The film as a function of time. render(t) sets every style from the time alone, so any frame can be drawn in any
// order: render.mjs screenshots them one by one. Nothing here uses a clock, a timer or a CSS animation.
//
// One world, two cuts. Objects lie on a desk in world pixels; a camera decides what the frame shows. The cuts differ
// only in where the server lies (scenes.css) and in the camera track (CAMERA below).
'use strict'

const query = new URLSearchParams(location.search)
const FORMAT = query.get('format') === 'tall' ? 'tall' : 'wide'
const LANG = query.get('lang') === 'id' ? 'id' : 'en'
const FRAME = FORMAT === 'tall' ? { W: 720, H: 896, cap: 236 } : { W: 1280, H: 720, cap: 150 }
document.documentElement.dataset.format = FORMAT
document.documentElement.dataset.lang = LANG
document.documentElement.lang = LANG

// The three parts. The page uses the same times for its chapter buttons (site/film.js reads them from the track).
const ACT = { one: 3.6, two: 13.0, three: 19.8, end: 42.0 }
const DURATION = 46.5
const BENCH = 356

const $ = (id) => document.getElementById(id)
const clamp = (v, a = 0, b = 1) => Math.min(b, Math.max(a, v))
const seg = (t, a, b) => (t <= a ? 0 : t >= b ? 1 : (t - a) / (b - a))
const mix = (a, b, p) => a + (b - a) * p
const inOut = (p) => (p < 0.5 ? 4 * p * p * p : 1 - Math.pow(-2 * p + 2, 3) / 2)
const out = (p) => 1 - Math.pow(1 - p, 3)
const outExpo = (p) => (p >= 1 ? 1 : 1 - Math.pow(2, -10 * p))
const inCubic = (p) => p * p * p
const outBack = (p) => 1 + 2.2 * Math.pow(p - 1, 3) + 1.2 * Math.pow(p - 1, 2)

let S // strings
const rects = {}
const slots = {}
const typed = {}
let flyers = []
let caps = []
let camera = []

function rectOf(el) {
  const r = el.getBoundingClientRect()
  return { x: r.left, y: r.top, w: r.width, h: r.height }
}
function union(...list) {
  const x = Math.min(...list.map((r) => r.x))
  const y = Math.min(...list.map((r) => r.y))
  const right = Math.max(...list.map((r) => r.x + r.w))
  const bottom = Math.max(...list.map((r) => r.y + r.h))
  return { x, y, w: right - x, h: bottom - y }
}
const part = (r, top, height) => ({ x: r.x, y: r.y + top, w: r.w, h: height })

// A camera position that shows a rectangle of the world, with some air around it.
function see(rect, pad = 24, max = 1.6) {
  const stageH = FRAME.H - FRAME.cap
  const z = Math.min(max, FRAME.W / (rect.w + pad * 2), stageH / (rect.h + pad * 2))
  return { x: rect.x + rect.w / 2, y: rect.y + rect.h / 2, z }
}

function prepareTyping(el) {
  const text = el.textContent
  const seen = document.createElement('span')
  const rest = document.createElement('span')
  seen.className = 'seen'
  rest.className = 'rest'
  rest.textContent = text
  el.replaceChildren(seen, rest)
  return { el, text, seen, rest, count: -1 }
}
function type(line, t, from, duration) {
  const p = seg(t, from, from + duration)
  const count = Math.round(p * line.text.length)
  line.el.classList.toggle('typing', p > 0 && p < 1)
  if (count === line.count) return
  line.count = count
  line.seen.textContent = line.text.slice(0, count)
  line.rest.textContent = line.text.slice(count)
}

// Things arrive by rising a little, and leave by fading.
function show(el, t, from, until = Infinity, o = {}) {
  const dur = o.dur ?? 0.45
  const k = seg(t, from, from + dur)
  const gone = seg(t, until, until + 0.35)
  el.style.opacity = out(k) * (1 - gone)
  const rise = (1 - outExpo(k)) * (o.rise ?? 22) + gone * (o.sink ?? 0)
  const turn = (1 - outExpo(k)) * (o.turn ?? 0)
  el.style.transform = `translateY(${rise}px) rotate(${turn}deg)`
}

function buildFlyer(from, to, start, end, bend = 0.22, kind = 'chip') {
  const el = document.createElement('b')
  el.className = kind
  el.textContent = kind === 'key' ? S.key : S.value
  $('flyers').append(el)
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  $('routes').append(path)
  return { el, path, from, to, start, end, bend, kind }
}
function arc(a, b, bend, p) {
  const mx = (a.x + b.x) / 2
  const my = (a.y + b.y) / 2
  const dx = b.x - a.x
  const dy = b.y - a.y
  // The control point lies beside the straight line, always on its upper side, so the value is lifted and set down.
  const side = dx >= 0 ? 1 : -1
  const cx = mx + dy * bend * side
  const cy = my - Math.abs(dx) * bend - Math.abs(dy) * 0.08
  const q = 1 - p
  return { x: q * q * a.x + 2 * q * p * cx + p * p * b.x, y: q * q * a.y + 2 * q * p * cy + p * p * b.y }
}

const CAPTIONS = [
  ['hook1', -1, 1.85, true],
  ['hook2', 1.95, 3.5, true],
  ['a1a', 4.0, 6.6],
  ['a1b', 6.9, 9.6],
  ['a1c', 9.8, 12.9],
  ['a2a', 13.4, 15.7],
  ['a2b', 16.0, 19.7],
  ['a3a', 20.4, 24.3],
  ['a3b', 24.75, 26.3, true],
  ['a3c', 26.6, 30.0],
  ['a3d', 30.8, 34.0],
  ['a3e', 34.6, 37.7],
  ['a3f', 37.9, 39.7],
  ['a3g', 39.9, 41.9],
]

// Camera tracks: [start of the move, its length, target]. The camera rests on a target until the next move starts.
function tracks() {
  const R = rects
  const browserAndChat = union(R.browser, R.chat3)
  const linkLines = union(rectOf($('c3-said')), rectOf($('c3-keyline')))
  const wide = [
    [0, 0, see(part(R.chat1, 0, 210), 60, 1.5)],
    [1.95, 1.3, see(R.envfile, 70, 1.6)],
    [3.5, 0.9, see(union(R.chat1, R.server), 24)],
    [6.5, 1.1, see(union(R.hist, R.prov, R.chat1), 24)],
    [12.9, 0.9, see(R.chat2, 50, 1.25)],
    [15.6, 1.0, see(union(R.term, R.chat2), 30, 0.95)],
    [19.6, 1.0, see(union(R.chat3, R.serverBig), 10)],
    [23.2, 0.9, see(R.envelope, 110, 1.45)],
    [25.4, 1.1, see(union(R.chat3, R.serverBig), 10)],
    [27.7, 0.9, see(linkLines, 90, 1.3)],
    [30.1, 1.1, see(browserAndChat, 0)],
    [34.3, 1.0, see(R.opened, 60, 1.25)],
    [37.5, 0.9, see(browserAndChat, 0)],
  ]
  const tall = [
    [0, 0, see(part(R.chat1, 0, 210), 20)],
    [1.95, 1.3, see(R.envfile, 40, 1.25)],
    [3.5, 0.9, see(R.c1agent, 20)],
    // The camera goes to the source and comes back with the value.
    [4.55, 0.4, see(R.envfile, 40, 1.12)],
    [4.95, 0.9, see(R.c1agent, 20)],
    [7.45, 1.1, see(union(R.hist, R.prov), 20)],
    [12.9, 0.9, see(R.chat2, 20)],
    [15.6, 1.0, see(R.term, 20)],
    [19.6, 1.0, see(part(R.chat3, 0, 400), 20)],
    [21.8, 1.0, see(R.serverBig, 16)],
    [23.2, 0.9, see(R.envelope, 60, 1.4)],
    [25.4, 1.0, see(rectOf(document.querySelector('#chat3 .ran')), 28)],
    [26.7, 0.9, see(union(rectOf($('c3-o1')), linkLines), 28)],
    [30.1, 1.1, see(R.browser, 10)],
    [34.3, 1.0, see(R.opened, 24, 1.2)],
    [37.5, 0.9, see(R.browser, 10)],
  ]
  return FORMAT === 'tall' ? tall : wide
}

function cameraAt(t) {
  let at = camera[0][2]
  for (let i = 1; i < camera.length; i++) {
    const [start, length, to] = camera[i]
    if (t <= start) break
    const p = inOut(seg(t, start, start + length))
    at = { x: mix(at.x, to.x, p), y: mix(at.y, to.y, p), z: Math.exp(mix(Math.log(at.z), Math.log(to.z), p)) }
  }
  // While the camera rests, nothing moves: a hold costs the film almost no bytes, and the eye has time to read.
  let z = at.z
  let y = at.y
  // The seal lands: the desk takes the blow.
  const hit = t - STAMP_HIT
  if (hit > 0 && hit < 0.6) {
    const decay = Math.exp(-hit * 9)
    z *= 1 + 0.045 * decay
    y += Math.sin(hit * 46) * 5 * decay
  }
  return { x: at.x, y, z }
}

const STAMP_HIT = 24.6

// The cursor: where it is at which time, in world pixels. It moves like a hand: fast in the middle, slow on arrival.
let cursorPath = []
function cursorAt(t) {
  let i = 0
  while (i < cursorPath.length - 1 && cursorPath[i + 1].t <= t) i++
  const a = cursorPath[i]
  const b = cursorPath[i + 1]
  if (!b || t <= a.t) return a
  const start = b.t - b.move
  if (t <= start) return a
  const p = inOut(seg(t, start, b.t))
  const lift = Math.sin(Math.PI * p) * Math.min(46, Math.hypot(b.x - a.x, b.y - a.y) * 0.07)
  return { x: mix(a.x, b.x, p), y: mix(a.y, b.y, p) - lift }
}
const CLICKS = [30.25, 31.55, 33.75, 38.15]

function center(r, fx = 0.5, fy = 0.5) {
  return { x: r.x + r.w * fx, y: r.y + r.h * fy }
}

function render(t) {
  t = clamp(t, 0, DURATION)
  const cam = cameraAt(t)
  const cx = FRAME.W / 2 - cam.x * cam.z
  const cy = (FRAME.H - FRAME.cap) / 2 - cam.y * cam.z
  $('world').style.transform = `translate(${cx}px, ${cy}px) scale(${cam.z})`
  // The desk lies deeper than the paper: its grain moves less than the sheets do.
  const deep = Math.pow(cam.z, 0.6)
  $('desk').style.backgroundSize = `${96 * deep}px ${96 * deep}px`
  $('desk').style.backgroundPosition = `${FRAME.W / 2 - cam.x * deep * 0.6}px ${(FRAME.H - FRAME.cap) / 2 - cam.y * deep * 0.6}px`

  // Hook, and act 1: an agent that prints it
  show($('chat1'), t, -1, ACT.two - 0.1, { sink: 30 })
  type(typed.ask, t, -0.45, 1.75)
  show($('c1-agent'), t, 3.9)
  type(typed.c1cmd, t, 4.1, 0.8)
  show($('c1-out'), t, 5.1, Infinity, { rise: 0, dur: 0.2 })
  show($('c1-said'), t, 6.35, Infinity, { rise: 10 })
  show($('hist'), t, 6.9, ACT.two - 0.3, { sink: 24 })
  show($('prov'), t, 7.15, ACT.two - 0.3, { sink: 24 })

  // Act 2: a careful agent
  show($('chat2'), t, ACT.two, ACT.three - 0.1, { rise: -46, turn: -2.2, dur: 0.6, sink: 30 })
  show($('c2-agent'), t, 13.5)
  show($('c2-a'), t, 13.6, Infinity, { rise: 10 })
  show($('c2-b'), t, 14.7, Infinity, { rise: 10 })
  show($('term'), t, 15.9, ACT.three - 0.3, { sink: 24 })
  show($('todo1'), t, 16.5, Infinity, { rise: 10, dur: 0.3 })
  show($('todo2'), t, 17.0, Infinity, { rise: 10, dur: 0.3 })
  show($('todo3'), t, 17.5, Infinity, { rise: 10, dur: 0.3 })
  $('caret').style.opacity = Math.floor(t * 2) % 2 ? 0.15 : 1

  // Act 3: with CinderSeal
  show($('chat3'), t, ACT.three, Infinity, { rise: -46, turn: 2.2, dur: 0.6 })
  show($('c3-agent'), t, 20.3)
  type(typed.c3cmd, t, 20.5, 1.5)
  const grow = inOut(seg(t, 21.9, 22.5))
  $('bench').style.height = `${grow * BENCH}px`
  $('bench').style.overflow = grow < 1 ? 'hidden' : 'visible'
  show($('bench-note'), t, 24.9, 26.4, { rise: 8 })

  // The value sinks into the envelope and turns into ciphertext on the way.
  const sink = inOut(seg(t, 23.3, 23.85))
  const letter = $('letter')
  letter.style.transform = `translateY(${sink * 96}px)`
  const scrambled = Math.round(seg(t, 23.15, 23.7) * S.value.length)
  letter.textContent = HEX.slice(0, scrambled) + S.value.slice(scrambled)
  letter.classList.toggle('cipher', scrambled > S.value.length / 2)

  // The flap folds down, then the wax.
  const fold = inOut(seg(t, 23.85, 24.3))
  const angle = 180 - fold * 180
  $('flap').style.transform = `rotateX(${angle}deg)`
  $('flap').firstElementChild.firstElementChild.style.fill = angle > 90 ? '#e9dfd1' : ''
  const fall = seg(t, STAMP_HIT - 0.3, STAMP_HIT)
  const settle = seg(t, STAMP_HIT, STAMP_HIT + 0.35)
  const stamp = $('stamp')
  stamp.style.opacity = seg(t, STAMP_HIT - 0.3, STAMP_HIT - 0.18)
  const size = fall < 1 ? mix(2.7, 1, inCubic(fall)) : 1 + 0.09 * Math.sin(Math.PI * settle) * (1 - settle)
  const squash = fall < 1 ? 1 : 1 - 0.12 * Math.sin(Math.PI * Math.min(1, settle * 2)) * (1 - settle)
  stamp.style.transform = `translateY(${(1 - inCubic(fall)) * -70}px) rotate(${(1 - out(fall)) * -16}deg) scale(${size}, ${size * squash})`
  const ring = seg(t, STAMP_HIT, STAMP_HIT + 0.55)
  $('ripple').style.opacity = ring > 0 && ring < 1 ? (1 - ring) * 0.7 : 0
  $('ripple').style.transform = `scale(${1 + out(ring) * 1.5})`

  // The program prints, the agent answers, and the sealed envelope becomes the link.
  show($('c3-o1'), t, 25.6, Infinity, { rise: 0, dur: 0.15 })
  show($('c3-o2'), t, 25.85, Infinity, { rise: 0, dur: 0.15 })
  document.querySelector('[data-slot="c3-key0"]').classList.add('on')
  show($('c3-o3'), t, 26.1, Infinity, { rise: 0, dur: 0.15 })
  show($('c3-said'), t, 26.6, Infinity, { rise: 10 })
  show($('c3-link'), t, 26.95, Infinity, { rise: 10 })
  show($('c3-keyline'), t, 27.3, Infinity, { rise: 10 })
  const trip = seg(t, 26.7, 27.6)
  const envelope = $('envelope')
  if (trip > 0) {
    const from = center(rects.envelope)
    const p = inOut(trip)
    const at = arc(from, center(slots['c3-seal']), 0.16, p)
    const scale = mix(1, 0.15, p)
    envelope.style.transform = `translate(${at.x - from.x}px, ${at.y - from.y}px) scale(${scale})`
    envelope.style.opacity = 1 - seg(trip, 0.86, 1)
  } else {
    // The blow of the seal, felt by the paper.
    const hit = t - STAMP_HIT
    const dip = hit > 0 && hit < 0.5 ? Math.sin(hit * 30) * 5 * Math.exp(-hit * 10) : 0
    envelope.style.transform = `translateY(${dip}px)`
    envelope.style.opacity = 1
  }
  const mini = document.querySelector('[data-slot="c3-seal"]')
  mini.classList.toggle('on', trip > 0.86)
  mini.style.transform = `scale(${trip >= 1 ? 1 + 0.25 * Math.sin(Math.PI * seg(t, 27.6, 27.9)) : 1})`

  // Your browser
  show($('browser'), t, 30.2, Infinity, { rise: 60, dur: 0.7 })
  const field = $('field')
  field.classList.toggle('focus', t >= 31.55 && t < 33.75)
  // Pasted, not typed: the dots are there at once.
  $('dots').textContent = '•'.repeat(Math.round(seg(t, 32.6, 32.72) * 29))
  $('fcaret').style.opacity = t >= 31.55 && t < 33.75 && Math.floor(t * 2.5) % 2 === 0 ? 1 : 0
  $('break').classList.toggle('down', t >= 33.75 && t < 33.95)
  const crack = seg(t, 33.9, 34.5)
  $('cseal').style.opacity = crack > 0 ? 0 : 1
  $('cbroken').style.opacity = crack > 0 ? 1 : 0
  const wide = crack < 0.52 ? out(crack / 0.52) * 1.75 : mix(1.75, 1, inOut((crack - 0.52) / 0.48))
  $('half-l').style.transform = `translate(${-3 * wide}px, ${wide}px) rotate(${-8 * wide}deg)`
  $('half-r').style.transform = `translate(${3.5 * wide}px, ${2 * wide}px) rotate(${10 * wide}deg)`
  const turnPage = seg(t, 34.45, 34.95)
  const burn = seg(t, 38.3, 39.5)
  $('closed').style.opacity = 1 - seg(turnPage, 0, 0.5)
  $('closed').style.transform = `scale(${1 - 0.03 * turnPage})`
  $('opened').style.opacity = burn >= 1 ? 0 : out(seg(turnPage, 0.4, 1))
  $('opened').style.transform = `translateY(${(1 - outExpo(seg(turnPage, 0.4, 1))) * 26}px)`
  $('readchip').style.transform = `scale(${1 + 0.16 * Math.sin(Math.PI * seg(t, 35.3, 35.8))})`

  // The seal burns: an ember line goes down the page and leaves the page that opens nothing.
  const line = burn * (rects.opened.h + 24)
  $('opened').style.clipPath = burn > 0 ? `inset(${line}px -40px -40px -40px)` : ''
  $('gone').style.opacity = burn > 0 ? 1 : 0
  $('gone').style.clipPath = `inset(-40px -40px ${Math.max(-40, rects.gone.h - line)}px -40px)`
  $('burnline').style.opacity = burn > 0 && burn < 1 ? Math.min(1, (1 - burn) * 8) : 0
  $('burnline').style.transform = `translateY(${74 + line - 5}px)`
  $('reload').style.transform = `rotate(${inOut(seg(t, 38.15, 38.8)) * 360}deg)`

  // The value, flying. A copy leaves; the original stays where it was.
  for (const f of flyers) {
    const a = slots[f.from]
    const b = slots[f.to]
    const raw = seg(t, f.start, f.end)
    const p = inOut(raw)
    const landed = raw >= 1
    document.querySelector(`[data-slot="${f.to}"]`).classList.toggle('on', landed && f.to !== 'paste' && !(f.to === 'mouth' && t > 27.7))
    if (raw <= 0 || landed) {
      f.el.style.opacity = 0
    } else {
      const at = arc(a, b, f.bend, p)
      const lift = Math.sin(Math.PI * p)
      f.el.style.opacity = 1
      f.el.style.transform = `translate(${at.x}px, ${at.y}px) scale(${1 + 0.16 * lift}) rotate(${Math.sin(Math.PI * 2 * p) * -2.5}deg)`
      f.el.style.boxShadow = `inset 0 0 0 1.5px rgb(207 74 18 / ${f.kind === 'key' ? 0 : 0.45}), 0 ${6 + 22 * lift}px ${10 + 26 * lift}px -8px rgb(52 28 18 / ${0.25 + 0.3 * lift})`
    }
    // The route it took stays on the desk in act 1: this is how far the value has spread.
    if (f.route) {
      let d = ''
      const steps = Math.round(p * 28)
      for (let i = 0; i <= steps; i++) {
        const q = arc(center(a), center(b), f.bend, i / 28)
        d += `${i ? 'L' : 'M'}${q.x.toFixed(1)} ${q.y.toFixed(1)}`
      }
      f.path.setAttribute('d', steps > 0 ? d : '')
      f.path.style.opacity = 1 - seg(t, ACT.two - 0.4, ACT.two)
    }
  }
  // The original in .env draws the eye in the hook, and whenever a copy leaves.
  const pulse = Math.sin(Math.PI * seg(t, 2.6, 3.3)) + Math.sin(Math.PI * seg(t, 4.75, 5.15)) + Math.sin(Math.PI * seg(t, 22.35, 22.75))
  $('origin').style.transform = `scale(${1 + 0.14 * pulse})`
  $('origin').style.boxShadow = `inset 0 0 0 1.5px rgb(207 74 18 / 0.45), 0 0 0 ${pulse * 9}px rgb(207 74 18 / ${0.22 * pulse})`
  // In act 1 the leaked copies keep glowing.
  const throb = t > 9.8 && t < ACT.two ? 0.5 + 0.5 * Math.sin((t - 9.8) * 4.2) : 0
  for (const name of ['c1-out', 'c1-said', 'hist', 'prov']) {
    document.querySelector(`[data-slot="${name}"]`).style.boxShadow =
      `inset 0 0 0 1.5px rgb(207 74 18 / 0.45), 0 0 0 ${throb * 7}px rgb(207 74 18 / ${0.2 * throb})`
  }

  // Cursor
  const cur = cursorAt(t)
  const shown = seg(t, 29.2, 29.5) * (1 - seg(t, 39.9, 40.3))
  let pressed = 0
  let ringAt = -1
  for (const c of CLICKS) {
    if (t >= c - 0.08 && t < c + 0.14) pressed = 1
    if (t >= c && t < c + 0.45) ringAt = c
  }
  $('cursor').style.opacity = shown
  $('cursor').style.transform = `translate(${cur.x - 5}px, ${cur.y - 2}px) scale(${1 - 0.14 * pressed})`
  const click = $('click')
  if (ringAt < 0) click.style.opacity = 0
  else {
    const p = seg(t, ringAt, ringAt + 0.45)
    click.style.opacity = (1 - p) * 0.55
    click.style.transform = `translate(${cur.x}px, ${cur.y}px) scale(${0.4 + out(p) * 0.9})`
  }

  // Titles
  const act = t < ACT.two ? 0 : t < ACT.three ? 1 : 2
  const starts = [ACT.one, ACT.two, ACT.three]
  const ends = [ACT.two - 0.25, ACT.three - 0.25, ACT.end - 0.2]
  const tagIn = outExpo(seg(t, starts[act], starts[act] + 0.5))
  const tagOut = seg(t, ends[act], ends[act] + 0.2)
  $('tag-n').textContent = act + 1
  $('tag-name').textContent = S.tags[act]
  $('tag').style.opacity = t < ACT.one ? 0 : tagIn * (1 - tagOut)
  $('tag').style.transform = `translateY(${(1 - tagIn) * 16}px)`
  for (const c of caps) {
    const k = seg(t, c.from, c.from + 0.35)
    const gone = seg(t, c.until, c.until + 0.2)
    c.el.style.opacity = out(k) * (1 - gone)
    c.el.style.transform = `translateY(${(1 - outExpo(k)) * 20}px)`
  }

  // End frame
  const end = $('end')
  const up = outExpo(seg(t, ACT.end, ACT.end + 0.8))
  end.style.visibility = t < ACT.end ? 'hidden' : 'visible'
  end.style.transform = `translateY(${(1 - up) * 100}%)`
  show($('have1'), t, ACT.end + 0.45, Infinity, { rise: 40, dur: 0.6 })
  show($('have2'), t, ACT.end + 0.85, Infinity, { rise: 40, dur: 0.6 })
  show($('have3'), t, ACT.end + 1.25, Infinity, { rise: 40, dur: 0.6 })
  show($('sign'), t, ACT.end + 1.9, Infinity, { rise: 0, dur: 0.3 })
  const drop = seg(t, ACT.end + 1.9, ACT.end + 2.2)
  const rest = seg(t, ACT.end + 2.2, ACT.end + 2.6)
  const seal = $('sign').firstElementChild
  seal.style.transform = `scale(${drop < 1 ? mix(2.2, 1, inCubic(drop)) : 1 + 0.08 * Math.sin(Math.PI * rest) * (1 - rest)}) rotate(${(1 - out(drop)) * -14}deg)`
  $('sign').lastElementChild.style.opacity = out(seg(t, ACT.end + 2.15, ACT.end + 2.6))
  $('sign').lastElementChild.style.transform = `translateX(${(1 - outExpo(seg(t, ACT.end + 2.15, ACT.end + 2.8))) * 24}px)`
}

let HEX = ''

async function start() {
  await new Promise((resolve, reject) => {
    const script = document.createElement('script')
    script.src = `strings.${LANG}.js`
    script.onload = resolve
    script.onerror = reject
    document.head.append(script)
  })
  S = window.STRINGS
  for (const el of document.querySelectorAll('[data-s]')) el.innerHTML = S[el.dataset.s]
  HEX = '82 b7 0e ee 7f 1a 50 39 be f0'.slice(0, S.value.length)
  for (const [key, from, until, big] of CAPTIONS) {
    const el = document.createElement('p')
    const span = document.createElement('span')
    // A word with a hyphen stays on one line.
    span.innerHTML = S.caps[key].replace(/(\S+-\S+)/g, '<i>$1</i>')
    el.append(span)
    if (big) el.className = 'big'
    $('caps').append(el)
    caps.push({ el, span, from, until })
  }
  await document.fonts.ready
  await Promise.all([...document.fonts].map((font) => font.load()))

  // The tag sits on the right of the caption band in the wide cut, and above the caption in the tall cut.
  const tag = $('tag')
  if (FORMAT === 'tall') {
    tag.style.top = 'auto'
    tag.style.bottom = `${FRAME.cap - 50}px`
  } else {
    tag.style.left = 'auto'
    tag.style.top = 'auto'
    tag.style.right = '44px'
    tag.style.bottom = `${(FRAME.cap - 44) / 2 + 6}px`
  }
  // Captions shrink until they fit their lines: two in the wide cut beside the tag, three in the tall cut under it.
  let widest = 0
  for (const name of S.tags) {
    $('tag-name').textContent = name
    widest = Math.max(widest, tag.offsetWidth)
  }
  const room = FORMAT === 'tall' ? { width: FRAME.W - 64, height: 150 } : { width: FRAME.W - 88 - widest - 48, height: 112 }
  for (const c of caps) {
    c.span.style.maxWidth = `${room.width}px`
    let size = parseFloat(getComputedStyle(c.el).fontSize)
    while (c.span.offsetHeight > room.height && size > 28) {
      size -= 1
      c.el.style.fontSize = `${size}px`
      c.el.style.lineHeight = `${Math.round(size * 1.13)}px`
    }
    if (FORMAT === 'tall') c.el.style.height = `${room.height}px`
  }

  typed.ask = prepareTyping(document.querySelector('#chat1 .bubble'))
  typed.c1cmd = prepareTyping($('c1-cmd'))
  typed.c3cmd = prepareTyping($('c3-cmd'))

  // Measure everything once, before any transform: these are world coordinates.
  for (const id of ['hist', 'prov', 'term', 'browser', 'server', 'envfile', 'envelope', 'opened', 'gone', 'field', 'break', 'reload', 'textbox']) rects[id] = rectOf($(id))
  for (const id of ['chat1', 'chat2', 'chat3']) rects[id] = rectOf($(id))
  rects.c1agent = rectOf($('c1-agent'))
  rects.c1ran = rectOf(document.querySelector('#chat1 .ran'))
  rects.c3agent = rectOf($('c3-agent'))
  rects.serverBig = { ...rects.server, h: rects.server.h + BENCH }
  for (const el of document.querySelectorAll('[data-slot]')) slots[el.dataset.slot] = rectOf(el)
  rects.href = rectOf($('c3-href'))

  flyers = [
    { ...buildFlyer('env', 'c1-out', 4.9, 5.85), route: true },
    buildFlyer('c1-out', 'c1-said', 6.1, 6.6, 0.5),
    { ...buildFlyer('c1-said', 'hist', 7.5, 8.45, 0.14), route: true },
    { ...buildFlyer('c1-said', 'prov', 8.0, 8.95, 0.1), route: true },
    buildFlyer('env', 'mouth', 22.4, 23.25, 0.3),
    buildFlyer('c3-key0', 'c3-key', 27.5, 28.1, 0.5, 'key'),
    buildFlyer('c3-key', 'paste', 31.75, 32.65, 0.12, 'key'),
  ]
  camera = tracks()

  const link = center(rects.href, 0.42, 0.6)
  const fieldAt = center(rects.field, 0.3, 0.55)
  const button = center(rects.break, 0.56, 0.6)
  const reload = center(rects.reload, 0.55, 0.6)
  cursorPath = [
    { t: 29.2, x: link.x + 260, y: link.y + 210 },
    { t: 30.15, move: 0.9, x: link.x, y: link.y },
    { t: 31.45, move: 1.05, x: fieldAt.x, y: fieldAt.y },
    { t: 33.65, move: 0.6, x: button.x, y: button.y },
    { t: 35.0, move: 0.8, x: button.x + 150, y: button.y + 70 },
    { t: 38.05, move: 0.8, x: reload.x, y: reload.y },
    { t: 39.6, move: 0.9, x: reload.x + 120, y: reload.y + 170 },
  ]

  render(Number(query.get('t') || 0))
  window.film = { render, duration: DURATION, acts: ACT, frame: FRAME }
}
start()
