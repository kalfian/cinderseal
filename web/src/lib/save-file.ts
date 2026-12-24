import { safeFileName } from './format'

/** Always saved as plain bytes: the browser must not render or run what a sender put in a seal. */
export function saveFile(file: File) {
  const url = URL.createObjectURL(new Blob([file], { type: 'application/octet-stream' }))
  const link = document.createElement('a')
  link.href = url
  link.download = safeFileName(file.name)
  document.body.append(link)
  link.click()
  link.remove()
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
