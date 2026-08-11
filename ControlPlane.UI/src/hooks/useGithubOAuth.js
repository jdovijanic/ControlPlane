import { useEffect, useRef, useState } from 'react'
import { useLanguage } from '../i18n/LanguageContext.jsx'

function currentRedirectUri() {
  return window.location.origin + window.location.pathname.replace(/\/+$/, '')
}

// Wraps the GitHub OAuth wire protocol: building the authorize URL,
// exchanging the returned code for an access token, and loading the
// authenticated user's repositories once a token exists.
export function useGithubOAuth(api, appendActivity) {
  const { t } = useLanguage()
  const [accessToken, setAccessToken] = useState('')
  const [repositories, setRepositories] = useState([])
  const [loadingRepos, setLoadingRepos] = useState(false)

  const exchangeInFlight = useRef(false)
  const exchangedCode = useRef('')
  const loadedForToken = useRef('')

  const connect = async () => {
    const payload = await api.get(`/api/github/oauth-url?state=controlplane&redirectUri=${encodeURIComponent(currentRedirectUri())}`)
    window.location.assign(payload.url)
  }

  // Returns true if this call actually performed the exchange (so the caller
  // knows whether to advance the wizard), false if it was a no-op.
  const exchangeCode = async (code) => {
    if (!code || exchangeInFlight.current || exchangedCode.current === code) {
      return false
    }

    exchangeInFlight.current = true
    try {
      const payload = await api.post('/api/github/oauth/exchange', { code, redirectUri: currentRedirectUri() })
      setAccessToken(payload.accessToken)
      exchangedCode.current = code
      appendActivity(t('hooks.githubAuthorized'))
      return true
    } finally {
      exchangeInFlight.current = false
    }
  }

  useEffect(() => {
    if (!accessToken || loadedForToken.current === accessToken) {
      return
    }
    loadedForToken.current = accessToken

    const load = async () => {
      setLoadingRepos(true)
      try {
        const list = await api.get('/api/github/oauth/repositories', { Authorization: `Bearer ${accessToken}` })
        setRepositories(Array.isArray(list) ? list : [])
        appendActivity(t('hooks.reposLoaded', { count: list.length }))
      } catch (error) {
        appendActivity(t('hooks.repoLoadFailed', { error: error.message }))
      } finally {
        setLoadingRepos(false)
      }
    }
    load()
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [accessToken])

  return { accessToken, repositories, loadingRepos, connect, exchangeCode }
}
