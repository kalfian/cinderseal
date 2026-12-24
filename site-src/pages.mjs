// The three pages. Every word comes from en.mjs or id.mjs; commands and program output are written here once.
import { BASE, FILES, REPO, code, layout, plain, shot, url } from './layout.mjs'

const SEAL = `grep '^DB_PASSWORD=' .env | cinderseal seal`
const COMMANDS = [SEAL, 'cinderseal seal id_deploy.pub config.yaml', 'cinderseal seal --generate --save ./new-password', `cinderseal open --dir ~/received '&lt;link&gt;'`]
const COMPOSE = `mkdir cinderseal &amp;&amp; cd cinderseal
curl -fsSL -o compose.yaml https://raw.githubusercontent.com/kalfian/cinderseal/main/compose.https.yaml
echo "CINDERSEAL_DOMAIN=seal.example.com" &gt; .env
docker compose up -d
docker compose logs cinderseal`
const DOWNLOAD = `curl -fsSLO https://github.com/kalfian/cinderseal/releases/latest/download/cinderseal-linux-amd64
curl -fsSLO https://github.com/kalfian/cinderseal/releases/latest/download/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS &amp;&amp;
  install -Dm755 cinderseal-linux-amd64 ~/.local/bin/cinderseal`
const LOGIN = 'cinderseal login https://seal.example.com'
// The same words as in the app, under Menu > API & integrations. English in every language: it is for the agent.
const PROMPT =
  'Set up CinderSeal on this computer by following https://seal.example.com/llms.txt. Check every step first and do only what is missing: install the cinderseal program, connect its MCP server to yourself, and check whether I am signed in. If I am not, give me the one command to run in my own terminal. Never ask me for the API token, and never write a secret into our chat. At the end, tell me what was already there, what you changed and what is left for me.'
const prompt = (t, tag) => `<div class="prompt">
          <${tag}>${t.setup.promptH}</${tag}>
          <p>${t.setup.promptP}</p>
          ${code(PROMPT).replace('<pre>', '<pre lang="en">')}
          <p class="sheet-note">${t.setup.promptNote}</p>
        </div>
        <p class="or">${t.setup.promptOr}</p>`
const CLAUDE = 'claude mcp add --scope user cinderseal -- cinderseal mcp'
// The chapter buttons jump to just before each part of the film (video/scenes.js: ACT).
const PARTS = [3.4, 12.9, 19.7]
const FILM_END = 46.5

function film(r, lang, t) {
  const video = (cut, width, height) => `<video class="film-video ${cut}" controls muted playsinline preload="none" width="${width}" height="${height}" poster="${r}video/cinderseal-${lang}-${cut}.webp" aria-label="${plain(t.film.label)}">
        <source src="${r}video/cinderseal-${lang}-${cut}.mp4" type="video/mp4">
        <a href="${r}video/cinderseal-${lang}-${cut}.mp4">${t.film.download}</a>
      </video>`
  return `<figure class="film" id="demo" data-play="${t.film.play}">
      <div class="film-screen">
      ${video('wide', 1600, 900)}
      ${video('tall', 900, 1120)}
      </div>
      <ol class="film-parts" aria-label="${t.film.partsLabel}">
${t.film.parts.map(([name, what], i) => `        <li><button type="button" data-at="${PARTS[i]}" data-until="${PARTS[i + 1] ?? FILM_END}"><span class="n" aria-hidden="true">${i + 1}</span><span class="name">${name}</span> <span class="what">${what}</span></button></li>`).join('\n')}
      </ol>
      <figcaption>
        <details class="script">
          <summary>${t.film.scriptTitle}</summary>
          <p>${t.film.scriptNote}</p>
          <ol>
${t.film.script.map(([name, text]) => `            <li><strong>${name}.</strong> ${text}</li>`).join('\n')}
          </ol>
          <p class="sheet-note">${t.film.honest}</p>
        </details>
      </figcaption>
    </figure>`
}

const anatomy = (t) => `<div class="anatomy sheet">
${t.safe.parts.map(([part, text], i) => `      <div${i ? ' class="kept"' : ''}>
        <p class="part">${part}</p>
        <p>${text}</p>
      </div>`).join('\n')}
    </div>`

function faqLd(lang, t) {
  return {
    '@type': 'FAQPage',
    '@id': `${url(lang, 'index')}#faq`,
    inLanguage: lang,
    mainEntity: t.faq.items.map(([q, a]) => ({ '@type': 'Question', name: q, acceptedAnswer: { '@type': 'Answer', text: plain(a) } })),
  }
}

export function index(lang, t) {
  const jsonld = {
    '@context': 'https://schema.org',
    '@graph': [
      {
        '@type': 'SoftwareApplication',
        '@id': `${BASE}#software`,
        name: 'CinderSeal',
        description: t.meta.description,
        url: url(lang, 'index'),
        image: `${BASE}img/preview${lang === 'id' ? '-id' : ''}.png`,
        applicationCategory: 'SecurityApplication',
        operatingSystem: 'Docker',
        isAccessibleForFree: true,
        license: 'https://www.gnu.org/licenses/agpl-3.0.html',
        sameAs: REPO,
        softwareHelp: `${REPO}/blob/main/docs/MCP.md`,
        inLanguage: ['en', 'id'],
        author: { '@type': 'Person', name: 'kalfian', url: 'https://github.com/kalfian' },
        offers: { '@type': 'Offer', price: '0', priceCurrency: 'USD' },
      },
      faqLd(lang, t),
    ],
  }
  const body = ({ r }) => `  <div class="wrap hero">
    <p class="eyebrow">${t.hero.eyebrow}</p>
    <h1>${t.hero.h1}</h1>
    <div class="hero-row">
      <p class="lead">${t.hero.lead}</p>
      <p class="actions"><a class="button" href="#setup">${t.cta.install}</a> <a class="button quiet" href="${REPO}">${t.cta.source}</a></p>
    </div>
    ${film(r, lang, t)}
    <ul class="facts">
${t.facts.map(([k, v]) => `      <li><strong>${k}</strong> <span>${v}</span></li>`).join('\n')}
    </ul>
  </div>

  <section class="band" id="compare" aria-labelledby="compare-title">
    <div class="wrap">
      <h2 id="compare-title">${t.compare.h2}</h2>
      <p class="lead">${t.compare.lead}</p>
      <table class="ways">
        <thead>
          <tr>${t.compare.cols.map((c) => `<th scope="col">${c}</th>`).join('')}</tr>
        </thead>
        <tbody>
${t.compare.rows.map(([way, got, kept, tone]) => `          <tr class="${tone}"><th scope="row">${way}</th><td data-col="${t.compare.cols[1]}">${got}</td><td data-col="${t.compare.cols[2]}">${kept}</td></tr>`).join('\n')}
        </tbody>
      </table>
    </div>
  </section>

  <section class="wrap" id="use" aria-labelledby="use-title">
    <h2 id="use-title">${t.use.h2}</h2>
    <p class="lead">${t.use.lead}</p>
    <ol class="use">
      <li>
        <h3>${t.use.steps[0].h}</h3>
        <p>${t.use.steps[0].p}</p>
        <div class="window term">
          <pre>$ ${SEAL}
<span class="out">Link:     https://seal.example.com/s/ID<wbr>#KEY
Password: <b class="once">${t.use.key}</b>
Opens 1 time(s) for users of this server, until 2026-12-25T09:00:00Z</span></pre>
        </div>
        <p>${t.use.steps[0].after}</p>
      </li>
      <li>
        <h3>${t.use.steps[1].h}</h3>
        <p>${t.use.steps[1].p}</p>
        ${shot(r, 'open', lang, 960, 1240, t.use.steps[1].alt)}
      </li>
      <li>
        <h3>${t.use.steps[2].h}</h3>
        <p>${t.use.steps[2].p}</p>
        ${shot(r, 'opened', lang, 960, 1240, t.use.steps[2].alt)}
      </li>
    </ol>
    <p class="aside">${t.use.aside}</p>
  </section>

  <section class="wrap" id="flow" aria-labelledby="flow-title">
    <h2 id="flow-title">${t.safe.h2}</h2>
    <p class="lead">${t.safe.lead}</p>
    ${anatomy(t)}
    <ul class="points">
${t.safe.points.map(([h, p]) => `      <li><h3>${h}</h3><p>${p}</p></li>`).join('\n')}
    </ul>
    <p class="more"><a class="button quiet" href="${FILES.how}">${t.safe.more}</a></p>
    <div class="open">
      <div>
        <h3>${t.safe.openH}</h3>
        <p>${t.safe.openLead}</p>
      </div>
      <ul>
${t.safe.open.map((line) => `        <li>${line}</li>`).join('\n')}
      </ul>
    </div>
    <aside class="notice" aria-label="${t.safe.noticeLabel}">
      <p><strong>${t.safe.noticeH}</strong></p>
      <p>${t.safe.noticeP}</p>
    </aside>
  </section>

  <section class="wrap split" id="commands" aria-labelledby="commands-title">
    <div class="head">
      <h2 id="commands-title">${t.agents.h2}</h2>
      <p class="lead">${t.agents.lead}</p>
      <ul class="tags" aria-label="${t.agents.listLabel}">
${t.agents.list.map((name) => `        <li>${name}</li>`).join('\n')}
      </ul>
    </div>
    <ul class="commands">
${t.agents.commands.map(([h, p], i) => `      <li>
        <h3>${h}</h3>
        <p>${p}</p>
        ${code(COMMANDS[i])}
      </li>`).join('\n')}
    </ul>
  </section>

  <section class="wrap people" aria-labelledby="people-title">
    <div>
      <h2 id="people-title">${t.people.h2}</h2>
${t.people.p.map((p) => `      <p>${p}</p>`).join('\n')}
      <ul class="ticks">
${t.people.list.map((line) => `        <li>${line}</li>`).join('\n')}
      </ul>
    </div>
    ${shot(r, 'new', lang, 1536, 1020, t.people.alt)}
  </section>

  <section class="wrap" id="limits" aria-labelledby="limits-title">
    <h2 id="limits-title">${t.limits.h2}</h2>
    <p class="lead">${t.limits.lead}</p>
    <ul class="limits">
${t.limits.items.map(([h, p]) => `      <li><h3>${h}</h3><p>${p}</p></li>`).join('\n')}
    </ul>
  </section>

  <section class="wrap" id="setup" aria-labelledby="setup-title">
    <h2 id="setup-title">${t.setup.h2}</h2>
    <p class="lead">${t.setup.lead}</p>
    <div class="split phase">
      <div class="head">
        <h3>${t.setup.serverH}</h3>
        <p>${t.setup.serverP}</p>
      </div>
      <ol class="steps">
        <li>
          <h4>${t.setup.startH}</h4>
          <p>${t.setup.startP}</p>
          ${code(COMPOSE)}
        </li>
        <li>
          <h4>${t.setup.adminH}</h4>
          <p>${t.setup.adminP}</p>
        </li>
      </ol>
    </div>
    <div class="split phase" id="agents">
      <div class="head">
        <h3>${t.setup.agentH}</h3>
        <p>${t.setup.agentP}</p>
      </div>
      <div>
        ${prompt(t, 'h4')}
      <ol class="steps">
        <li>
          <h4>${t.setup.shortGet}</h4>
          <p>${t.setup.shortGetP(`${FILES.setup}#agents`)}</p>
        </li>
        <li>
          <h4>${t.setup.shortLogin}</h4>
          <p>${t.setup.shortLoginP}</p>
          ${code(LOGIN)}
        </li>
        <li>
          <h4>${t.setup.shortConnect}</h4>
          <p>${t.setup.shortConnectP(`${FILES.setup}#connect`)}</p>
          ${code(CLAUDE)}
        </li>
      </ol>
      </div>
    </div>
    <p class="more"><a class="button quiet" href="${FILES.setup}">${t.cta.guide}</a></p>
  </section>

  <section class="wrap" id="questions" aria-labelledby="faq-title">
    <h2 id="faq-title">${t.faq.h2}</h2>
    <div class="faq">
${t.faq.items.map(([q, a]) => `      <div><h3>${q}</h3><p>${a}</p></div>`).join('\n')}
    </div>
  </section>

  <section class="closing" aria-labelledby="closing-title">
    <div class="wrap">
      <svg viewBox="0 0 64 64" aria-hidden="true"><use href="#seal"/></svg>
      <div>
        <h2 id="closing-title">${t.closing.h2}</h2>
        <p>${t.closing.p}</p>
        <p class="actions"><a class="button" href="#setup">${t.cta.install}</a> <a class="button quiet" href="${REPO}">${t.cta.source}</a></p>
      </div>
    </div>
  </section>`
  return layout({ lang, t, page: 'index', title: t.meta.title, description: t.meta.description, scripts: ['film.js', 'site.js'], jsonld, body })
}

export function how(lang, t) {
  const h = t.how
  const body = () => `  <div class="wrap page-head">
    <p class="eyebrow"><a href="./">${t.cta.back}</a></p>
    <h1 id="flow-title">${h.h1}</h1>
    <p class="lead">${h.lead}</p>
  </div>
  <div class="wrap" id="flow">
    <table class="flow" role="table" aria-labelledby="flow-title">
      <thead role="rowgroup">
        <tr role="row">
          <th scope="col" role="columnheader">${h.cols[0]}</th>
          <th scope="col" role="columnheader">${h.cols[1]}</th>
          <th scope="col" role="columnheader" class="chat-col">${h.cols[2]}</th>
          <th scope="col" role="columnheader">${h.cols[3]}</th>
        </tr>
      </thead>
      <tbody role="rowgroup">
${h.rows.map((row) => `        <tr role="row">
          <th scope="row" role="rowheader"><span class="step">${row.step}</span> <span class="what">${row.what}</span></th>
          <td role="cell"><span class="col" aria-hidden="true">${h.short[0]}</span><div>${row.you}</div></td>
          <td role="cell" class="chat-col"><span class="col" aria-hidden="true">${h.short[1]}</span><div>${row.chat}</div></td>
          <td role="cell"><span class="col" aria-hidden="true">${h.short[2]}</span><div>${row.server}</div></td>
        </tr>`).join('\n')}
      </tbody>
    </table>
    <p class="aside">${h.aside}</p>

    <h2 class="needs" id="server">${h.diskH}</h2>
    <div class="window disk">
      <p class="bar">${h.diskBar}</p>
      <div class="pane">
        <div>
          <h3>blobs/ID</h3>
          <p class="sheet-note">${h.blobNote}</p>
          <pre aria-hidden="true"><span class="off">0000</span>  82 b7 0e ee 7f 1a 50 39<span class="gutter">  ......P9</span>
<span class="off">0008</span>  be f0 7e c2 34 7f 06 6e<span class="gutter">  ..~.4..n</span>
<span class="off">0010</span>  d0 8f 5d c7 51 24 47 e3<span class="gutter">  ..].Q$G.</span>
<span class="off">0018</span>  40 43 00 02 6b 6e 54 55<span class="gutter">  @C..knTU</span>
<span class="off">0020</span>  94 a0 65 68 5d 64 c4 98<span class="gutter">  ..eh]d..</span>
<span class="off">0028</span>  0b b8 d4 54 4a 87 21 a9<span class="gutter">  ...TJ.!.</span>
<span class="off">…</span></pre>
          <p class="sheet-note">${h.blobAfter}</p>
        </div>
        <div>
          <h3>cinderseal.db</h3>
          <p class="sheet-note">${h.dbNote}</p>
          <dl class="row">
${h.row.map(([k, v]) => `            <div><dt>${k}</dt><dd>${v}</dd></div>`).join('\n')}
            <div class="blind"><dt>${h.salt[0]}</dt><dd><span class="scrap" aria-hidden="true">9a 01 ad 21 9e …</span><span class="sr">${h.salt[1]}</span></dd></div>
            <div class="blind"><dt>${h.hashes[0]}</dt><dd><span class="scrap" aria-hidden="true">b5 9c f6 a1 5e …</span><span class="sr">${h.hashes[1]}</span></dd></div>
          </dl>
        </div>
      </div>
    </div>
    <h2 class="needs">${h.needsH}</h2>
    ${anatomy(t)}
    <p class="aside">${h.after}</p>
    <p class="aside">${h.check}</p>
    <p class="more actions"><a class="button quiet" href="./#limits">${h.next}</a> <a class="button" href="${FILES.setup}">${t.cta.install}</a></p>
  </div>`
  return layout({ lang, t, page: 'how', title: t.meta.howTitle, description: t.meta.howDescription, scripts: ['site.js'], body })
}

export function setup(lang, t) {
  const s = t.setup
  const body = () => `  <div class="wrap page-head">
    <p class="eyebrow"><a href="./">${t.cta.back}</a></p>
    <h1>${s.pageH1}</h1>
    <p class="lead">${s.lead}</p>
  </div>
  <div class="wrap" id="setup">
    <div class="split phase">
      <div class="head">
        <h2>${s.serverH}</h2>
        <p>${s.serverP}</p>
      </div>
      <ol class="steps">
        <li>
          <h3>${s.startH}</h3>
          <p>${s.startP}</p>
          ${code(COMPOSE)}
          <p>${s.proxy}</p>
        </li>
        <li>
          <h3>${s.adminH}</h3>
          <p>${s.adminP}</p>
        </li>
      </ol>
    </div>
    <div class="split phase" id="agents">
      <div class="head">
        <h2>${s.agentH}</h2>
        <p>${s.agentP}</p>
        <p>${s.agentLlms}</p>
      </div>
      <div>
        ${prompt(t, 'h3')}
      <ol class="steps">
        <li>
          <h3>${s.getH}</h3>
          <p>${s.getP}</p>
          ${code(DOWNLOAD)}
          <p>${s.getOther}</p>
          <p>${s.getPath}</p>
        </li>
        <li>
          <h3>${s.loginH}</h3>
          <p>${s.loginP}</p>
          ${code(LOGIN)}
          <p>${s.loginAsk}</p>
          <ul class="asks">
            <li>${s.loginToken}</li>
          </ul>
          <p>${s.loginFolder}</p>
        </li>
        <li id="connect">
          <h3>${s.connectH}</h3>
          <p>${s.connectP}</p>
          <ul class="choices">
            <li>
              <h4>Claude Code</h4>
              ${code(CLAUDE)}
            </li>
            <li>
              <h4>Antigravity CLI (agy)</h4>
              ${code('agy mcp add cinderseal -- cinderseal mcp')}
              <p>${s.untested}</p>
            </li>
            <li>
              <h4>Hermes Agent</h4>
              ${code('hermes mcp add cinderseal -- cinderseal mcp')}
              <p>${s.reload}</p>
            </li>
            <li>
              <h4>Codex CLI</h4>
              ${code('codex mcp add cinderseal -- cinderseal mcp')}
            </li>
            <li>
              <h4>${s.another}</h4>
              <p>${s.anotherP}</p>
            </li>
          </ul>
          <p>${s.tokenNote}</p>
        </li>
        <li>
          <h3>${s.tryH}</h3>
          <p>${s.tryP}</p>
          ${code(s.tryAsk)}
          <p>${s.tryAfter}</p>
        </li>
      </ol>
      </div>
    </div>
    <p class="more actions"><a class="button quiet" href="${FILES.how}">${t.foot.how}</a> <a class="button quiet" href="./#limits">${t.limits.h2}</a></p>
  </div>`
  return layout({ lang, t, page: 'setup', title: t.meta.setupTitle, description: t.meta.setupDescription, scripts: ['site.js'], body })
}

export function sitemap() {
  const entry = (page) =>
    ['en', 'id']
      .map(
        (lang) => `  <url>
    <loc>${url(lang, page)}</loc>
    <xhtml:link rel="alternate" hreflang="en" href="${url('en', page)}"/>
    <xhtml:link rel="alternate" hreflang="id" href="${url('id', page)}"/>
    <xhtml:link rel="alternate" hreflang="x-default" href="${url('en', page)}"/>
  </url>`,
      )
      .join('\n')
  return `<?xml version="1.0" encoding="UTF-8"?>
<!--
  Written by site-src/build.mjs.
  There is no robots.txt on purpose. Crawlers read it only at the root of a domain, here kalfian.github.io/robots.txt,
  and a project page cannot publish there. Submit this sitemap in the search consoles instead.
-->
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
${Object.keys(FILES).map(entry).join('\n')}
</urlset>
`
}
