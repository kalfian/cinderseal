// What every page shares: the head, the header with the language switch, the footer.
export const BASE = 'https://kalfian.github.io/cinderseal/'
export const REPO = 'https://github.com/kalfian/cinderseal'
export const FILES = { index: '', how: 'how-it-works.html', setup: 'setup.html' }

const WAX =
  'M32.0 4.0C35.0 3.5 38.6 2.3 41.4 3.1C44.2 3.8 46.9 6.4 49.0 8.5C51.2 10.7 52.6 13.4 54.3 15.8C56.1 18.2 58.1 20.3 59.6 23.0C61.0 25.7 63.0 29.0 63.0 32.0C63.0 35.0 60.9 38.2 59.4 40.9C57.9 43.6 55.9 45.7 54.2 48.1C52.4 50.5 50.9 52.8 48.8 55.1C46.7 57.4 44.5 60.7 41.7 61.9C38.9 63.0 35.0 62.6 32.0 62.0C29.0 61.4 26.4 59.3 23.5 58.2C20.6 57.2 17.4 57.2 14.7 55.8C12.0 54.4 9.0 52.4 7.4 49.9C5.8 47.4 5.6 43.7 5.2 40.7C4.7 37.7 4.8 34.9 4.8 32.0C4.8 29.1 4.6 26.2 5.0 23.2C5.4 20.2 5.4 16.4 7.1 13.9C8.7 11.4 12.1 9.7 14.8 8.4C17.6 7.1 20.7 6.7 23.5 5.9C26.4 5.2 29.0 4.5 32.0 4.0Z'
const FLAME = 'M33 12.5C34 21 45 25.5 45 37.5A13 13 0 0 1 19 37.5C19 31 23.4 28.6 24 22.6C27.2 24.6 28.6 27 28.8 29.6C32 25.4 33.6 19.6 33 12.5Z'

export const url = (lang, page) => `${BASE}${lang === 'id' ? 'id/' : ''}${FILES[page]}`
/** Text for an attribute or for JSON-LD: tags removed, entities kept as characters. */
export const plain = (html) =>
  html
    .replace(/<[^>]+>/g, '')
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/\s+/g, ' ')
    .trim()
const attr = (text) => plain(text).replace(/&/g, '&amp;').replace(/"/g, '&quot;')

export function layout({ lang, t, page, title, description, scripts = [], jsonld, body }) {
  // English lies at the root and Indonesian in id/, so everything shared is one folder up from there.
  const r = lang === 'id' ? '../' : ''
  const other = lang === 'id' ? 'en' : 'id'
  const here = (p) => (FILES[p] === '' ? './' : FILES[p])
  const to = (target) => (target === lang ? here(page) : (target === 'id' ? 'id/' : '../') + FILES[page])
  const home = page === 'index' ? '' : './'
  return `<!doctype html>
<html lang="${lang}">
<head>
<meta charset="utf-8">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'self'; font-src 'self'; img-src 'self'; media-src 'self'; script-src 'self'; base-uri 'none'; form-action 'none'">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${attr(title)}</title>
<meta name="description" content="${attr(description)}">
<meta name="referrer" content="no-referrer">
<meta name="color-scheme" content="light dark">
<meta name="theme-color" content="#efe8de" media="(prefers-color-scheme: light)">
<meta name="theme-color" content="#151110" media="(prefers-color-scheme: dark)">
<link rel="canonical" href="${url(lang, page)}">
<link rel="alternate" hreflang="en" href="${url('en', page)}">
<link rel="alternate" hreflang="id" href="${url('id', page)}">
<link rel="alternate" hreflang="x-default" href="${url('en', page)}">
<link rel="icon" href="${r}favicon.svg" type="image/svg+xml">
<link rel="alternate" type="text/plain" href="${r}llms.txt" title="Summary for AI agents">
<link rel="preload" href="${r}fonts/fraunces-latin-wght-normal.woff2" as="font" type="font/woff2" crossorigin>
<link rel="preload" href="${r}fonts/commissioner-latin-flar-normal.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="${r}style.css">
<meta property="og:type" content="website">
<meta property="og:site_name" content="CinderSeal">
<meta property="og:locale" content="${lang === 'id' ? 'id_ID' : 'en_US'}">
<meta property="og:locale:alternate" content="${lang === 'id' ? 'en_US' : 'id_ID'}">
<meta property="og:title" content="${attr(title)}">
<meta property="og:description" content="${attr(description)}">
<meta property="og:url" content="${url(lang, page)}">
<meta property="og:image" content="${BASE}img/preview${lang === 'id' ? '-id' : ''}.png">
<meta property="og:image:width" content="1200">
<meta property="og:image:height" content="630">
<meta property="og:image:alt" content="${attr(t.meta.imageAlt)}">
<meta name="twitter:card" content="summary_large_image">
<meta name="twitter:title" content="${attr(title)}">
<meta name="twitter:description" content="${attr(description)}">
<meta name="twitter:image" content="${BASE}img/preview${lang === 'id' ? '-id' : ''}.png">
<meta name="twitter:image:alt" content="${attr(t.meta.imageAlt)}">
${jsonld ? `<script type="application/ld+json">\n${JSON.stringify(jsonld, null, 2)}\n</script>\n` : ''}${scripts.map((s) => `<script src="${r}${s}"${s === 'film.js' ? '' : ' defer'}></script>`).join('\n')}
</head>
<body>
<a class="skip" href="#main">${t.nav.skip}</a>
<svg width="0" height="0" class="sr" aria-hidden="true" focusable="false">
  <symbol id="seal" viewBox="0 0 64 64"><path class="wax" d="${WAX}"/><circle class="wax-ring" cx="32" cy="32" r="23"/><path class="wax-flame" d="${FLAME}"/><path class="wax-key" d="M32 33.6a3.9 3.9 0 0 0-2.1 7.2L28.8 46h6.4l-1.1-5.2A3.9 3.9 0 0 0 32 33.6Z"/></symbol>
  <symbol id="ash" viewBox="0 0 64 64"><path class="ash-edge" d="${WAX}"/><path class="ash-flame" d="${FLAME}"/></symbol>
</svg>

<header class="top">
  <div class="wrap">
    <a class="wordmark" href="${home || './'}"><svg viewBox="0 0 64 64" aria-hidden="true"><use href="#seal"/></svg>CinderSeal</a>
    <nav aria-label="${t.nav.label}">
      <ul>
        <li><a href="${home}#use">${t.nav.use}</a></li>
        <li><a href="${home}#flow">${t.nav.safe}</a></li>
        <li><a href="${home}#setup">${t.nav.setup}</a></li>
        <li><a href="${REPO}">GitHub</a></li>
      </ul>
    </nav>
    <p class="lang" id="lang"><span class="sr">${t.nav.language}: </span><a href="${to('en')}" lang="en" hreflang="en"${lang === 'en' ? ' aria-current="true"' : ''}><abbr title="English">EN</abbr></a><a href="${to('id')}" lang="id" hreflang="id"${lang === 'id' ? ' aria-current="true"' : ''}><abbr title="Bahasa Indonesia">ID</abbr></a></p>
  </div>
</header>

<main id="main" tabindex="-1">
${body({ r, home, other })}
</main>

<footer class="foot">
  <div class="wrap">
    <svg viewBox="0 0 64 64" aria-hidden="true" class="ash"><use href="#ash"/></svg>
    <div>
      <p>${t.foot.licence}</p>
      <p class="muted">${t.foot.quiet}</p>
      <ul>
        <li><a href="${REPO}">${t.foot.source}</a></li>
        <li><a href="${here('how')}">${t.foot.how}</a></li>
        <li><a href="${here('setup')}">${t.foot.setup}</a></li>
        <li><a href="${REPO}/blob/main/docs/THREAT_MODEL.md">${t.foot.threat}</a></li>
        <li><a href="${REPO}/blob/main/docs/API.md">HTTP API</a></li>
        <li><a href="${REPO}/blob/main/SECURITY.md">${t.foot.security}</a></li>
        <li><a href="${r}llms.txt">${t.foot.llms}</a></li>
      </ul>
    </div>
  </div>
</footer>
<p class="sr" id="copy-status" role="status"></p>
</body>
</html>
`
}

export const code = (text) => `<div class="code"><pre>${text}</pre></div>`
export const shot = (r, name, lang, width, height, alt, eager = false) => `<picture class="shot">
      <source srcset="${r}img/${name}-${lang}-dark.webp" media="(prefers-color-scheme: dark)">
      <img src="${r}img/${name}-${lang}-light.webp" width="${width}" height="${height}" ${eager ? '' : 'loading="lazy" '}decoding="async" alt="${attr(alt)}">
    </picture>`
