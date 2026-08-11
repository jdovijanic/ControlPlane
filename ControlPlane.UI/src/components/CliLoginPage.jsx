import { useEffect, useRef, useState } from 'react'
import { useApiClient } from '../hooks/useApiClient.js'
import { useLanguage } from '../i18n/LanguageContext.jsx'
import AuthForm from './AuthForm.jsx'
import LanguageSwitcher from './LanguageSwitcher.jsx'

// Rendered at /cli-login?session=<id> - the browser-facing half of the
// MCP server's device-flow login. A locally running MCP server has no
// session token yet, so it opens this page and polls the backend until the
// user authenticates here and we call /api/auth/cli/complete on its behalf.
function CliLoginPage({ sessionId }) {
  const { t } = useLanguage()
  const api = useApiClient('', '')
  const [authToken, setAuthToken] = useState('')
  const [status, setStatus] = useState('idle') // 'idle' | 'completing' | 'done' | 'error'
  const [error, setError] = useState('')
  // The cli-auth session is approved once, single-use server-side - guard
  // against React StrictMode's dev-mode double effect invocation firing this
  // twice. Deliberately no cancelled-on-cleanup guard on the resulting state
  // update: StrictMode calls this effect's cleanup between the two
  // invocations regardless, which would otherwise discard the in-flight
  // request's own successful response (see the identical fix in
  // VerifyEmailPage.jsx).
  const firedRef = useRef(false)

  const authedApi = useApiClient('', authToken)

  useEffect(() => {
    if (!authToken) return
    if (firedRef.current) return
    firedRef.current = true

    setStatus('completing')
    authedApi
      .post('/api/auth/cli/complete', { sessionId })
      .then(() => {
        setStatus('done')
      })
      .catch((err) => {
        setError(err.message)
        setStatus('error')
      })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authToken])

  return (
    <div className="app-shell auth-shell">
      <div className="bg-layer" aria-hidden="true"></div>
      <main className="main-grid" style={{ gridTemplateColumns: '1fr', justifyItems: 'center' }}>
        <div className="auth-brand" style={{ marginBottom: 28 }}>
          <div className="auth-brand-mark">
            <img src="/favicon.svg" alt="" width="36" height="36" />
          </div>
          <span>ControlPlane</span>
        </div>
        <section className="card auth-card" style={{ maxWidth: 380, width: '100%', borderRadius: 24, border: '1px solid rgba(255,255,255,0.1)', boxShadow: '0 24px 70px rgba(0,0,0,0.5)' }}>
          <div className="section-head section-head-row">
            <h2>{t('cliLogin.title')}</h2>
            <LanguageSwitcher />
          </div>

          {!sessionId && <p className="step-text">{t('cliLogin.missingSession')}</p>}

          {sessionId && status === 'idle' && !authToken && <AuthForm api={api} onAuthenticated={setAuthToken} />}

          {status === 'completing' && <p className="step-text">{t('cliLogin.connecting')}</p>}

          {status === 'done' && (
            <p className="step-text">{t('cliLogin.done')}</p>
          )}

          {status === 'error' && <p className="step-text error-text">{error}</p>}
        </section>
      </main>
    </div>
  )
}

export default CliLoginPage
