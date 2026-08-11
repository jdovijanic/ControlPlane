import { useEffect, useState } from 'react'
import { useLanguage } from '../i18n/LanguageContext.jsx'

const EMPTY_CONFIG = { host: '', port: 0, username: '', fromAddress: '', hasPassword: false, isSMTPReady: false }

// Loads the platform's SMTP config on mount (and whenever the API client
// changes), and exposes a way to save new values from the admin page -
// mirrors usePlatformGithubConfig.js.
export function usePlatformSmtpConfig(api, appendActivity) {
  const { t } = useLanguage()
  const [smtpConfig, setSmtpConfig] = useState(EMPTY_CONFIG)
  const [smtpConfigChecked, setSmtpConfigChecked] = useState(false)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    const load = async () => {
      try {
        const payload = await api.get('/api/platform/smtp-config')
        setSmtpConfig(payload)
      } catch {
        appendActivity(t('hooks.smtpConfigLoadFailed'))
      } finally {
        setSmtpConfigChecked(true)
      }
    }
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api])

  const saveConfig = async (config) => {
    setSaving(true)
    try {
      const payload = await api.put('/api/platform/smtp-config', config)
      setSmtpConfig(payload)
      appendActivity(t('hooks.smtpConfigSaved'))
      return payload
    } catch (error) {
      appendActivity(t('hooks.smtpConfigSaveFailed', { error: error.message }))
      throw error
    } finally {
      setSaving(false)
    }
  }

  return { smtpConfig, smtpConfigChecked, saving, saveConfig }
}
