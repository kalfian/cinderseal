// Adds a copy button to each command, and lets the language switch keep the section you are reading.
// Without JavaScript the page only lacks these two things.
const words = {
  en: { copy: 'Copy', copied: 'Copied', failed: 'Not copied', said: 'Command copied', sorry: 'The command was not copied. Select the text instead.' },
  id: { copy: 'Salin', copied: 'Tersalin', failed: 'Gagal disalin', said: 'Perintah disalin', sorry: 'Perintah tidak tersalin. Pilih teksnya secara manual.' },
}[document.documentElement.lang === 'id' ? 'id' : 'en']

if (navigator.clipboard) {
  const status = document.getElementById('copy-status')
  for (const box of document.querySelectorAll('.code')) {
    const button = document.createElement('button')
    button.type = 'button'
    button.className = 'copy'
    button.textContent = words.copy
    let timer
    button.addEventListener('click', async () => {
      let done = true
      try {
        await navigator.clipboard.writeText(box.querySelector('pre').textContent)
      } catch {
        done = false
      }
      button.textContent = done ? words.copied : words.failed
      status.textContent = done ? words.said : words.sorry
      clearTimeout(timer)
      timer = setTimeout(() => {
        button.textContent = words.copy
        status.textContent = ''
      }, 2000)
    })
    box.append(button)
  }
}

// EN and ID lead to the same page. With a section in the address, they lead to the same section.
function keepSection() {
  for (const link of document.querySelectorAll('#lang a')) link.hash = location.hash
}
addEventListener('hashchange', keepSection)
keepSection()
