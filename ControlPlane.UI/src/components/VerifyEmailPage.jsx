import { useEffect, useRef, useState } from 'react'
import { useApiClient } from '../hooks/useApiClient.js'
import { useLanguage } from '../i18n/LanguageContext.jsx'
import LanguageSwitcher from './LanguageSwitcher.jsx'

// Rendered at /verify-email?token=... - the link a user clicks from their
// verification email. Consumes the token, then logs them straight in.
function VerifyEmailPage({ token, onAuthenticated }) {
  const { t } = useLanguage()
  const api = useApiClient('', '')
  const [status, setStatus] = useState('verifying') // 'verifying' | 'done' | 'error'
  const [error, setError] = useState('')
  // The verify token is single-use server-side, so React StrictMode's
  // dev-mode double effect invocation must not fire this request twice - a
  // ref (unlike a plain variable) survives across that double-invoke. Unlike
  // a typical cancelled-on-cleanup guard, this must NOT bail out on the
  // resulting state update: StrictMode calls this effect's cleanup between
  // the two invocations regardless, which would otherwise discard the
  // in-flight request's own successful response.
  const firedRef = useRef(false)

  useEffect(() => {
    if (!token) {
      setStatus('error')
      setError(t('verifyEmail.missingToken'))
      return
    }
    if (firedRef.current) return
    firedRef.current = true

    api
      .post('/api/auth/verify', { token })
      .then((payload) => {
        onAuthenticated(payload.token, payload.user)
        setStatus('done')
      })
      .catch((err) => {
        setError(err.message)
        setStatus('error')
      })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [token])

  return (
    <div className="app-shell">
      <div className="bg-layer" aria-hidden="true"></div>
      <main className="main-grid" style={{ gridTemplateColumns: '1fr', justifyItems: 'center' }}>
        <section className="card workflow-card" style={{ maxWidth: 380, width: '100%' }}>
          <div className="section-head section-head-row">
            <h2>{t('verifyEmail.title')}</h2>
            <LanguageSwitcher />
          </div>
          {status === 'verifying' && <p className="step-text">{t('verifyEmail.verifying')}</p>}
          {status === 'done' && <p className="step-text">{t('verifyEmail.done')}</p>}
          {status === 'error' && <p className="step-text error-text">{error}</p>}
          {status === 'done' && <a className="inline-link" href="/">{t('verifyEmail.continue')}</a>}
        </section>
      </main>
    </div>
  )
}

export default VerifyEmailPage
