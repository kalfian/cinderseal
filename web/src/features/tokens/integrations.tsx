import { ArrowRight } from 'lucide-react'
import { TextLink } from '../../components/button'
import { PageHeading } from '../../components/heading'
import { useI18n } from '../../i18n'
import { McpGuide } from './mcp-guide'

/** Public: people can read how to connect an agent before they have an account. */
export function IntegrationsPage() {
  const { t } = useI18n()
  return (
    <div className="grid gap-10">
      <PageHeading title={t('integrations.title')}>
        <p>{t('integrations.intro')}</p>
        <TextLink to="/account/api" className="text-ink">
          {t('integrations.token')}
          <ArrowRight aria-hidden className="size-[1.125rem]" />
        </TextLink>
      </PageHeading>
      <McpGuide />
    </div>
  )
}
