import { createContext, useCallback, useContext, useMemo, useState } from 'react'
import { translations } from './translations.js'

const LANGUAGE_KEY = 'cp.language'
const LanguageContext = createContext(null)

function interpolate(str, vars) {
  if (!vars) return str
  return str.replace(/\{\{(\w+)\}\}/g, (_, key) => (vars[key] !== undefined ? vars[key] : `{{${key}}}`))
}

export function LanguageProvider({ children }) {
  const [lang, setLangState] = useState(() => localStorage.getItem(LANGUAGE_KEY) || 'en')

  const setLang = useCallback((next) => {
    localStorage.setItem(LANGUAGE_KEY, next)
    setLangState(next)
  }, [])

  const t = useCallback(
    (key, vars) => {
      const dict = translations[lang] || translations.en
      const raw = dict[key] ?? translations.en[key] ?? key
      return interpolate(raw, vars)
    },
    [lang],
  )

  const value = useMemo(() => ({ lang, setLang, t }), [lang, setLang, t])

  return <LanguageContext.Provider value={value}>{children}</LanguageContext.Provider>
}

// eslint-disable-next-line react-refresh/only-export-components
export function useLanguage() {
  const ctx = useContext(LanguageContext)
  if (!ctx) {
    throw new Error('useLanguage must be used within a LanguageProvider')
  }
  return ctx
}
