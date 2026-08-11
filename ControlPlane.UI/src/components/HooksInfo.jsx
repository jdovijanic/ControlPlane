import { useLanguage } from '../i18n/LanguageContext.jsx'

const EXAMPLE_HOOK = `// pb_hooks/main.pb.js
onRecordAfterCreateSuccess((e) => {
  console.log('New product created:', e.record.get('name'))
  e.next()
}, 'products')
`

function HooksStatus({ service }) {
  const { t } = useLanguage()
  if (!service) {
    return <p className="step-text">{t('hooksInfo.deployToSee')}</p>
  }
  if (service.hooksActive) {
    return (
      <p className="step-text">
        {t('hooksInfo.active', { count: service.hooksCount, plural: service.hooksCount === 1 ? '' : 's' })}
      </p>
    )
  }
  return <p className="step-text">{t('hooksInfo.none')}</p>
}

function HooksInfo({ service }) {
  const { t } = useLanguage()
  return (
    <div>
      <p className="step-text">
        {t('hooksInfo.intro1')}
      </p>
      <p className="step-text">
        {t('hooksInfo.intro2Before')} <code>pb_hooks/</code> {t('hooksInfo.folderWith')}{' '}
        <code>.pb.js</code> {t('hooksInfo.intro2After')}
      </p>
      <HooksStatus service={service} />
      <pre>{EXAMPLE_HOOK}</pre>
    </div>
  )
}

export default HooksInfo
