import { FileText, Paperclip, X } from 'lucide-react'
import { useId, useState } from 'react'
import { FieldError } from '../../components/field'
import { Meter } from '../../components/meter'
import { useI18n } from '../../i18n'
import type { Limits } from '../../lib/api-types'
import { safeFileName } from '../../lib/format'
import { addFiles, contentBytes } from '../../lib/seal-rules'

/** The part that gets encrypted: text and files on one sheet. */
export function Letter({
  text,
  files,
  limits,
  error,
  onText,
  onFiles,
}: {
  text: string
  files: File[]
  limits: Limits
  error?: string
  onText: (text: string) => void
  onFiles: (files: File[]) => void
}) {
  const { t, plural, size } = useI18n()
  const id = useId()
  const [dragging, setDragging] = useState(false)
  const [fileNote, setFileNote] = useState('')
  const bytes = contentBytes(text, files)

  function add(list: FileList | null) {
    if (!list || list.length === 0) return
    const result = addFiles(files, [...list], limits.maxFiles)
    onFiles(result.files)
    setFileNote(
      result.longNames > 0
        ? t('create.longName')
        : result.skipped > 0
          ? t('create.tooManyFiles', { max: limits.maxFiles, skipped: result.skipped })
          : '',
    )
  }

  return (
    <section
      aria-label={t('create.letter')}
      onDragOver={(event) => {
        if (!event.dataTransfer.types.includes('Files')) return
        event.preventDefault()
        setDragging(true)
      }}
      onDragLeave={(event) => {
        if (!event.currentTarget.contains(event.relatedTarget as Node | null)) setDragging(false)
      }}
      onDrop={(event) => {
        event.preventDefault()
        setDragging(false)
        add(event.dataTransfer.files)
      }}
      className={`grid rounded-base bg-paper shadow-sheet ${dragging ? 'outline-2 outline-offset-2 outline-ember' : ''}`}
    >
      <label htmlFor={`${id}-text`} className="justify-self-start px-4 pt-4 font-semibold sm:px-6 sm:pt-5">
        {t('create.text')}
      </label>
      <textarea
        id={`${id}-text`}
        value={text}
        onChange={(event) => onText(event.target.value)}
        placeholder={t('create.textPlaceholder')}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-error` : undefined}
        autoComplete="off"
        spellCheck={false}
        className="min-h-56 w-full resize-y rounded-base bg-transparent px-4 pt-2 pb-4 -outline-offset-2 sm:min-h-72 sm:px-6"
      />
      <div className="mx-4 grid gap-3 border-t border-line py-4 sm:mx-6">
        {files.length > 0 && (
          <ul className="grid">
            {files.map((file, index) => (
              <li key={index} className="flex items-center gap-3">
                <FileText aria-hidden className="size-5 shrink-0 text-muted" />
                <span className="min-w-0 flex-1 truncate">
                  <bdi>{safeFileName(file.name)}</bdi>
                </span>
                <span className="shrink-0 text-sm text-muted tabular-nums">{size(file.size)}</span>
                <button
                  type="button"
                  aria-label={t('create.removeFile', { name: safeFileName(file.name) })}
                  onClick={(event) => {
                    // The button disappears with its row, so focus moves to the file input.
                    event.currentTarget.closest('section')?.querySelector<HTMLElement>('input[type="file"]')?.focus()
                    onFiles(files.filter((_, i) => i !== index))
                    setFileNote('')
                  }}
                  className="-mr-3 grid size-11 shrink-0 place-items-center rounded-base text-muted hover:text-ink"
                >
                  <X aria-hidden className="size-5" />
                </button>
              </li>
            ))}
          </ul>
        )}
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <label className="relative inline-flex min-h-11 items-center gap-2 rounded-base border border-edge bg-field px-4 font-semibold hover:border-ink has-focus-visible:outline-2 has-focus-visible:outline-offset-2 has-focus-visible:outline-ink">
            <Paperclip aria-hidden className="size-[1.125rem]" />
            {t('create.addFiles')}
            <input
              type="file"
              multiple
              className="sr-only"
              aria-describedby={`${id}-drop`}
              onChange={(event) => {
                add(event.target.files)
                // Lets the same file be picked again after it was removed.
                event.target.value = ''
              }}
            />
          </label>
          <span id={`${id}-drop`} className="text-sm text-muted">
            {dragging ? t('create.dropNow') : t('create.drop', { max: plural('open.files', limits.maxFiles) })}
          </span>
        </div>
        <p role="status" className="text-sm font-semibold text-wax-text empty:hidden">
          {fileNote}
        </p>
        <Meter
          label={t('create.sizeLabel')}
          text={t('create.size', { used: size(bytes), max: size(limits.maxSealBytes) })}
          used={bytes}
          max={limits.maxSealBytes}
        />
        <FieldError id={`${id}-error`}>{error}</FieldError>
      </div>
    </section>
  )
}
