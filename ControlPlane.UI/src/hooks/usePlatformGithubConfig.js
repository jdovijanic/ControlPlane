import { useEffect, useState } from 'react'
import { useLanguage } from '../i18n/LanguageContext.jsx'

const EMPTY_CONFIG = { oauthClientId: '', hasOAuthClientSecret: false, isOAuthReady: false }

// Loads the platform's GitHub OAuth App config on mount (and whenever the API
// client changes, i.e. when the user edits the base URL), and exposes a way
// to save new values from the admin page.
export function usePlatformGithubConfig(api, appendActivity) {
  const { t } = useLanguage()
  const [githubConfig, setGithubConfig] = useState(EMPTY_CONFIG)
  const [githubConfigChecked, setGithubConfigChecked] = useState(false)
  const [saving, setSaving] = useState(false)

  useEffect(() => {
    const load = async () => {
      try {
        const payload = await api.get('/api/platform/github-config')
        setGithubConfig(payload)
      } catch {
        appendActivity(t('hooks.platformConfigLoadFailed'))
      } finally {
        setGithubConfigChecked(true)
      }
    }
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api])

  const saveConfig = async (oauthClientId, oauthClientSecret) => {
    setSaving(true)
    try {
      const payload = await api.put('/api/platform/github-config', { oauthClientId, oauthClientSecret })
      setGithubConfig(payload)
      appendActivity(t('hooks.githubConfigSaved'))
      return payload
    } catch (error) {
      appendActivity(t('hooks.githubConfigSaveFailed', { error: error.message }))
      throw error
    } finally {
      setSaving(false)
    }
  }

  return { githubConfig, githubConfigChecked, saving, saveConfig }
}
