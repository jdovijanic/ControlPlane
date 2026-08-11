import { useLanguage } from '../i18n/LanguageContext.jsx'

function LanguageSwitcher() {
  const { lang, setLang } = useLanguage()

  return (
    <div className="language-switcher">
      <button
        type="button"
        className={lang === 'en' ? 'lang-btn active' : 'lang-btn'}
        onClick={() => setLang('en')}
      >
        EN
      </button>
      <button
        type="button"
        className={lang === 'sr' ? 'lang-btn active' : 'lang-btn'}
        onClick={() => setLang('sr')}
      >
        SR
      </button>
    </div>
  )
}

export default LanguageSwitcher
