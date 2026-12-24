// Adds a copy button to each command. Without JavaScript the page only lacks these buttons.
if (navigator.clipboard) {
  const status = document.getElementById('copy-status')
  for (const box of document.querySelectorAll('.code')) {
    const button = document.createElement('button')
    button.type = 'button'
    button.className = 'copy'
    button.textContent = 'Copy'
    let timer
    button.addEventListener('click', async () => {
      let done = true
      try {
        await navigator.clipboard.writeText(box.querySelector('pre').textContent)
      } catch {
        done = false
      }
      button.textContent = done ? 'Copied' : 'Not copied'
      status.textContent = done ? 'Command copied' : 'The command was not copied. Select the text instead.'
      clearTimeout(timer)
      timer = setTimeout(() => {
        button.textContent = 'Copy'
        status.textContent = ''
      }, 2000)
    })
    box.append(button)
  }
}
