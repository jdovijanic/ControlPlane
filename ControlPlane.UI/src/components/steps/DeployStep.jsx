import DeploymentHistory from '../DeploymentHistory.jsx'
import { useLanguage } from '../../i18n/LanguageContext.jsx'

function DeployStep({ status, error, publicUrl, isDeploying, onDeploy, deployments, revertingId, onRevert }) {
  const { t } = useLanguage()
  return (
    <article className="flow-step">
      <h3>{t('deployStep.title')}</h3>
      <p className="step-text">{t('deployStep.status', { status: status || t('deployStep.notStarted') })}</p>
      {error && <p className="step-text error-text">{error}</p>}
      {publicUrl && (
        <p className="step-text">
          {t('deployStep.appUrl')} <a href={publicUrl} target="_blank" rel="noreferrer">{publicUrl}</a>
        </p>
      )}
      <div className="how-to-use">
        <p className="step-text"><strong>{t('deployStep.howToUseTitle')}</strong></p>
        <p className="step-text">{t('deployStep.howToUseIntro')}</p>
        <ul>
          <li className="step-text">{t('deployStep.howToUseAi')}</li>
          <li className="step-text">{t('deployStep.howToUseManual')}</li>
          <li className="step-text">{t('deployStep.howToUsePocketbase')}</li>
        </ul>
        <p className="step-text">{t('deployStep.howToUseNote')}</p>
      </div>
      <div className="deploy-actions">
        <button type="button" onClick={onDeploy} disabled={isDeploying}>
          {isDeploying ? t('deployStep.deploying') : t('deployStep.triggerDeploy')}
        </button>
      </div>
      <DeploymentHistory deployments={deployments || []} revertingId={revertingId} onRevert={onRevert} />
    </article>
  )
}

export default DeployStep
