// Renders the film in site/video/ from the scenes in this folder: one screenshot per frame, then ffmpeg.
//
//   node video/render.mjs                         all four films (en and id, wide and tall) with posters
//   node video/render.mjs --lang id --cut tall    one of them
//   node video/render.mjs --draft                 half the frame rate and a fast encode, written to --out
//   node video/render.mjs --stills 3,12.5,24.7    single frames as PNG, written to --out (for reviewing)
//
// Needs ffmpeg with libx264 and libwebp, and the Playwright that web/ already installs (cd web && npm ci).
// Frames go to a temporary folder (--tmp, default the system one) and are deleted afterwards.
import { spawn } from 'node:child_process'
import { createReadStream } from 'node:fs'
import { mkdir, mkdtemp, rm } from 'node:fs/promises'
import { createServer } from 'node:http'
import { createRequire } from 'node:module'
import { tmpdir } from 'node:os'
import { extname, join, normalize, resolve } from 'node:path'

const root = resolve(import.meta.dirname, '..')
const { chromium } = createRequire(join(root, 'web/package.json'))('playwright')

const args = process.argv.slice(2)
const option = (name, fallback) => {
  const i = args.indexOf(`--${name}`)
  return i < 0 ? fallback : args[i + 1]
}
const draft = args.includes('--draft')
const langs = option('lang') ? [option('lang')] : ['en', 'id']
const cuts = option('cut') ? [option('cut')] : ['wide', 'tall']
const fps = Number(option('fps', draft ? 15 : 30))
// 1.25 makes the wide cut 1600x900 and the tall cut 900x1120: sharp on dense screens, and four films stay near 12 MB.
const scale = Number(option('scale', draft ? 1 : 1.25))
const workers = Math.min(3, Number(option('workers', 3)))
const out = resolve(option('out', join(root, 'site/video')))
const stills = option('stills')
// The poster is the moment the wax lands.
const posterAt = Number(option('poster', 25.4))

const types = { '.html': 'text/html', '.css': 'text/css', '.js': 'text/javascript', '.woff2': 'font/woff2' }
const server = createServer((request, response) => {
  const path = normalize(decodeURIComponent(new URL(request.url, 'http://x').pathname))
  const file = join(root, path)
  if (!file.startsWith(root)) return response.writeHead(403).end()
  response.setHeader('Content-Type', types[extname(file)] ?? 'application/octet-stream')
  createReadStream(file)
    .on('error', () => response.writeHead(404).end())
    .pipe(response)
}).listen(0, '127.0.0.1')
await new Promise((done) => server.once('listening', done))
const origin = `http://127.0.0.1:${server.address().port}`

function run(command, list) {
  return new Promise((done, fail) => {
    const child = spawn(command, list, { stdio: ['ignore', 'ignore', 'pipe'] })
    let log = ''
    child.stderr.on('data', (chunk) => (log = (log + chunk).slice(-4000)))
    child.on('exit', (code) => (code === 0 ? done() : fail(new Error(`${command} failed:\n${log}`))))
  })
}
const ffmpeg = (list) => run('nice', ['-n', '10', 'ffmpeg', '-hide_banner', '-loglevel', 'error', '-y', '-threads', '4', ...list])

const browser = await chromium.launch()

async function open(lang, cut) {
  const context = await browser.newContext({
    viewport: cut === 'tall' ? { width: 720, height: 896 } : { width: 1280, height: 720 },
    deviceScaleFactor: scale,
  })
  const page = await context.newPage()
  page.on('pageerror', (error) => {
    throw error
  })
  await page.goto(`${origin}/video/scenes.html?lang=${lang}&cut=${cut}&format=${cut}`)
  await page.waitForFunction(() => window.film)
  return page
}

async function film(lang, cut) {
  const name = `cinderseal-${lang}-${cut}`
  const pages = await Promise.all(Array.from({ length: workers }, () => open(lang, cut)))
  const duration = await pages[0].evaluate(() => window.film.duration)

  if (stills) {
    await mkdir(out, { recursive: true })
    for (const at of stills.split(',')) {
      await pages[0].evaluate((t) => window.film.render(t), Number(at))
      await pages[0].screenshot({ path: join(out, `${name}-${String(at).padStart(5, '0')}.png`) })
    }
    await Promise.all(pages.map((page) => page.context().close()))
    return
  }

  const frames = await mkdtemp(join(option('tmp', tmpdir()), 'cinderseal-film-'))
  try {
    const total = Math.round(duration * fps)
    await Promise.all(
      pages.map(async (page, worker) => {
        for (let i = worker; i < total; i += workers) {
          await page.evaluate((t) => window.film.render(t), i / fps)
          await page.screenshot({ path: join(frames, `${String(i).padStart(5, '0')}.png`) })
        }
      }),
    )
    await mkdir(out, { recursive: true })
    const input = ['-framerate', String(fps), '-i', join(frames, '%05d.png'), '-an', '-pix_fmt', 'yuv420p']
    // Key frames are the expensive part of a film of text, so there are few: one every ten seconds, and one where each
    // chapter button of the page lands (site-src/pages.mjs: PARTS).
    const keys = ['-force_key_frames', '3.4,12.9,19.7']
    await ffmpeg([
      ...input,
      ...['-c:v', 'libx264', '-preset', draft ? 'veryfast' : 'veryslow', '-crf', option('crf', '27'), '-g', String(fps * 10), ...keys],
      ...['-profile:v', 'high', '-tune', 'animation', '-movflags', '+faststart', join(out, `${name}.mp4`)],
    ])
    if (!draft) {
      const poster = join(frames, `${String(Math.round(posterAt * fps)).padStart(5, '0')}.png`)
      await ffmpeg(['-i', poster, '-c:v', 'libwebp', '-quality', '82', '-preset', 'text', join(out, `${name}.webp`)])
    }
    console.log(`${name}: ${total} frames, ${duration} s`)
  } finally {
    await Promise.all(pages.map((page) => page.context().close()))
    await rm(frames, { recursive: true, force: true })
  }
}

try {
  for (const lang of langs) for (const cut of cuts) await film(lang, cut)
} finally {
  await browser.close()
  server.close()
}
