// Builds the landing pages in site/ from one set of templates and one file of words per language.
//
//   node site-src/build.mjs           writes site/*.html, site/id/*.html and site/sitemap.xml
//   node site-src/build.mjs --check   writes nothing, fails if those files are not what this would write
//
// No dependencies. The output is committed, because GitHub Pages publishes site/ as it is.
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join, resolve } from 'node:path'
import en from './en.mjs'
import id from './id.mjs'
import { how, index, setup, sitemap } from './pages.mjs'

const site = resolve(import.meta.dirname, '../site')
const check = process.argv.includes('--check')
const files = { 'sitemap.xml': sitemap() }
for (const [lang, t] of [['en', en], ['id', id]]) {
  const dir = lang === 'en' ? '' : 'id/'
  files[`${dir}index.html`] = index(lang, t)
  files[`${dir}how-it-works.html`] = how(lang, t)
  files[`${dir}setup.html`] = setup(lang, t)
}

let stale = 0
for (const [name, content] of Object.entries(files)) {
  const path = join(site, name)
  if (check) {
    const now = await readFile(path, 'utf8').catch(() => '')
    if (now !== content) {
      console.error(`stale: site/${name}`)
      stale++
    }
  } else {
    await mkdir(dirname(path), { recursive: true })
    await writeFile(path, content)
  }
}
if (stale) {
  console.error('Run: node site-src/build.mjs')
  process.exit(1)
}
console.log(check ? 'site/ is up to date' : `wrote ${Object.keys(files).length} files`)
