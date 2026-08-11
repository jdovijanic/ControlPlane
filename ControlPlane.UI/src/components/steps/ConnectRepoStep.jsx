import { useLanguage } from '../../i18n/LanguageContext.jsx'

function ConnectRepoStep({
  githubReady,
  onConnectGithub,
  manualRepoUrl,
  onManualRepoUrlChange,
  manualBranch,
  onManualBranchChange,
  onUseManualUrl,
}) {
  const { t } = useLanguage()
  return (
    <article className="flow-step">
      <h3>{t('connectRepoStep.title')}</h3>
      <p className="step-text">{t('connectRepoStep.intro')}</p>
      {!githubReady && <p className="step-text">{t('connectRepoStep.notConfigured')}</p>}
      <button type="button" onClick={onConnectGithub}>{t('connectRepoStep.connectGithub')}</button>

      <h3 style={{ marginTop: 18 }}>{t('connectRepoStep.orManually')}</h3>
      <div className="fields-grid">
        <label>
          {t('connectRepoStep.gitRepoUrl')}
          <input type="text" value={manualRepoUrl} onChange={(e) => onManualRepoUrlChange(e.target.value)} placeholder="https://github.com/user/repo.git" />
        </label>
        <label>
          {t('connectRepoStep.branch')}
          <input type="text" value={manualBranch} onChange={(e) => onManualBranchChange(e.target.value)} />
        </label>
      </div>
      <button type="button" className="ghost-btn" onClick={onUseManualUrl}>
        {t('connectRepoStep.useThisUrl')}
      </button>
    </article>
  )
}

export default ConnectRepoStep
