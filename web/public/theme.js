// Runs before first paint so the saved theme and language never flash. Keys match src/lib/preferences.ts.
try {
  const theme = localStorage.getItem('cinderseal.theme')
  if (theme === 'light' || theme === 'dark') document.documentElement.dataset.theme = theme
  if (localStorage.getItem('cinderseal.locale') === 'id') document.documentElement.lang = 'id'
} catch {
  // Storage is blocked: the system theme and English apply.
}
