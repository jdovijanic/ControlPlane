import AuthForm from './AuthForm.jsx'
import LanguageSwitcher from './LanguageSwitcher.jsx'
import { useLanguage } from '../i18n/LanguageContext.jsx'

function AuthGate({ api, onAuthenticated }) {
  const { t } = useLanguage()
  return (
    <div className="app-shell auth-shell">
      <div className="bg-layer" aria-hidden="true"></div>
      <div className="auth-layout">
        <div className="auth-info">
          <div className="auth-brand">
            <div className="auth-brand-mark">
              <img src="/favicon.svg" alt="" width="36" height="36" />
            </div>
            <span>ControlPlane</span>
          </div>
          <h2 className="auth-headline">{t('authGate.headline')}</h2>
          <p className="auth-sub">{t('authGate.sub')}</p>
          <ul className="auth-feature-list">
            <li><span className="auth-feature-dot"></span>{t('authGate.feature1')}</li>
            <li><span className="auth-feature-dot"></span>{t('authGate.feature2')}</li>
            <li><span className="auth-feature-dot"></span>{t('authGate.feature3')}</li>
          </ul>
        </div>
        <div className="auth-divider"></div>
        <section className="card auth-card">
          <div className="section-head section-head-row">
            <h2>{t('authGate.title')}</h2>
            <LanguageSwitcher />
          </div>
          <AuthForm api={api} onAuthenticated={onAuthenticated} />
        </section>
      </div>
    </div>
  )
}

export default AuthGate
