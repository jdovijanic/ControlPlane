import { useLanguage } from '../../i18n/LanguageContext.jsx'

function ChooseRepoStep({ loading, repositories, onChoose }) {
  const { t } = useLanguage()
  return (
    <article className="flow-step">
      <h3>{t('chooseRepoStep.title')}</h3>
      {loading && <p className="step-text">{t('chooseRepoStep.loading')}</p>}
      {repositories.length > 0 && (
        <div className="repo-list">
          {repositories.map((repo) => (
            <button key={repo.fullName} type="button" className="repo-item" onClick={() => onChoose(repo)}>
              <strong>{repo.fullName}</strong>
              <span>{t('chooseRepoStep.defaultBranch', { branch: repo.defaultBranch || 'main' })}</span>
            </button>
          ))}
        </div>
      )}
    </article>
  )
}

export default ChooseRepoStep
