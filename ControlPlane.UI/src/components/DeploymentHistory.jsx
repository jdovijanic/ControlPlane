import { useLanguage } from '../i18n/LanguageContext.jsx'

function formatTime(isoString) {
  return new Date(isoString).toLocaleString()
}

function DeploymentHistory({ deployments, revertingId, onRevert }) {
  const { t } = useLanguage()
  if (!deployments.length) {
    return null
  }

  const [latest] = deployments

  return (
    <div className="deployment-history">
      <p className="step-text">{t('deploymentHistory.recent', { count: deployments.length })}</p>
      <ul className="deployment-list">
        {deployments.map((deployment) => (
          <li key={deployment.id} className="deployment-row">
            <div>
              <span className={`deploy-status deploy-status-${deployment.status}`}>{deployment.status}</span>
              <span className="deploy-time">{formatTime(deployment.createdAt)}</span>
              {deployment.commitSha && (
                <span className="deploy-commit">
                  <code>{deployment.commitSha.slice(0, 7)}</code>
                  {deployment.commitMessage ? ` ${deployment.commitMessage}` : ''}
                </span>
              )}
            </div>
            {deployment.id === latest.id ? (
              <span className="deploy-live">{t('deploymentHistory.live')}</span>
            ) : (
              <button
                type="button"
                className="ghost-btn"
                disabled={deployment.status !== 'success' || revertingId === deployment.id}
                onClick={() => onRevert(deployment.id)}
              >
                {revertingId === deployment.id ? t('deploymentHistory.reverting') : t('deploymentHistory.revert')}
              </button>
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}

export default DeploymentHistory
