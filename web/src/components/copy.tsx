import { Check, Copy } from 'lucide-react'
import { useEffect, useState } from 'react'
import { useI18n } from '../i18n'
import { Button } from './button'

export function CopyButton({
  text,
  label,
  look,
  className,
}: {
  text: string
  label: string
  look?: 'wax' | 'outline'
  className?: string
}) {
  const { t } = useI18n()
  const [result, setResult] = useState<'copied' | 'failed'>()
  useEffect(() => {
    if (result !== 'copied') return
    const timer = setTimeout(() => setResult(undefined), 2500)
    return () => clearTimeout(timer)
  }, [result])

  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      setResult('copied')
    } catch {
      setResult('failed')
    }
  }

  return (
    <>
      <Button look={look} onClick={copy} className={className}>
        {result === 'copied' ? <Check aria-hidden /> : <Copy aria-hidden />}
        {label}
      </Button>
      <span role="status" className={result === 'failed' ? 'basis-full text-sm font-semibold text-wax-text' : 'sr-only'}>
        {result === 'copied' && t('action.copied')}
        {result === 'failed' && t('action.copyFailed')}
      </span>
    </>
  )
}
