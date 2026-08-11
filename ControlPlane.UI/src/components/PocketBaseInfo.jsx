import { useLanguage } from '../i18n/LanguageContext.jsx'

function PocketBaseInfo({ project }) {
  const { t } = useLanguage()
  if (!project?.pocketBase) {
    return <p className="step-text">{t('pocketBaseInfo.createProject')}</p>
  }

  const { pocketBase } = project

  return (
    <div className="kv-grid">
      <div>
        <span>{t('pocketBaseInfo.apiUrl')}</span>
        <strong>{pocketBase.url}</strong>
      </div>
      <div>
        <span>{t('pocketBaseInfo.adminUI')}</span>
        <strong>
          <a className="inline-link" href={`${pocketBase.url}/_/`} target="_blank" rel="noreferrer">
            {pocketBase.url}/_/
          </a>
        </strong>
      </div>
      <div>
        <span>{t('pocketBaseInfo.adminEmail')}</span>
        <strong>{pocketBase.adminEmail}</strong>
      </div>
      <div>
        <span>{t('pocketBaseInfo.adminPassword')}</span>
        <strong>{pocketBase.adminPassword}</strong>
      </div>
    </div>
  )
}

export default PocketBaseInfo
