import { useI18n } from '../i18n'
import { PageHeading } from './heading'

/** crypto.subtle exists only on HTTPS and localhost. */
export function InsecureContext() {
  const { t } = useI18n()
  return <PageHeading title={t('secure.title')}>{t('secure.body')}</PageHeading>
}
