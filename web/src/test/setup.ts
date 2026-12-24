import '@testing-library/jest-dom/vitest'
import { cleanup } from '@testing-library/react'
import { afterEach, vi } from 'vitest'

// The crypto tests run in Node, without a DOM.
if (typeof window !== 'undefined') {
  // jsdom has neither secure contexts nor modal dialogs.
  Object.defineProperty(window, 'isSecureContext', { value: true, writable: true })

  HTMLDialogElement.prototype.showModal = function () {
    this.open = true
  }
  HTMLDialogElement.prototype.close = function () {
    this.open = false
  }

  afterEach(() => {
    cleanup()
    sessionStorage.clear()
    localStorage.clear()
    vi.restoreAllMocks()
  })
}
