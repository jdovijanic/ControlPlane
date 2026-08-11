import { useLanguage } from '../i18n/LanguageContext.jsx'
import LanguageSwitcher from './LanguageSwitcher.jsx'

function Header({ eyebrow, title, subtitle, onLogout }) {
  const { t } = useLanguage()

  return (
    <header className="hero">
      <div className="hero-main">
        <div className="hero-brand">
          <img src="/favicon.svg" alt="" width="28" height="28" />
          <p className="eyebrow">{eyebrow}</p>
        </div>
        <h1>{title}</h1>
        <p className="subtitle">{subtitle}</p>
      </div>
      <div className="hero-actions">
        <LanguageSwitcher />
        {onLogout && (
          <button type="button" className="logout-btn" onClick={onLogout}>
            {t('header.logout')}
          </button>
        )}
      </div>
    </header>
  )
}

export default Header
