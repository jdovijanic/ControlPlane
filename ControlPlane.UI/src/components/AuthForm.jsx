import { useState } from 'react'
import { useLanguage } from '../i18n/LanguageContext.jsx'

// Shared login/register form used by both the main wizard's AuthGate and the
// CLI/MCP browser login page - same account system, same fields either way.
// Registration no longer logs the user in directly - it requires clicking a
// verification link emailed to them first (see VerifyEmailPage).
function AuthForm({ api, onAuthenticated }) {
  const { t } = useLanguage()
  const [mode, setMode] = useState('login') // 'login' | 'register'
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [registeredMessage, setRegisteredMessage] = useState('')
  const [needsVerification, setNeedsVerification] = useState(false)
  const [resendMessage, setResendMessage] = useState('')

  const submit = async (event) => {
    event.preventDefault()
    setBusy(true)
    setError('')
    setNeedsVerification(false)
    setResendMessage('')
    try {
      if (mode === 'register') {
        const payload = await api.post('/api/auth/register', { email, password })
        setRegisteredMessage(payload.message)
      } else {
        const payload = await api.post('/api/auth/login', { email, password })
        onAuthenticated(payload.token, payload.user)
      }
    } catch (err) {
      setError(err.message)
      if (mode === 'login' && err.message.toLowerCase().includes('verify your email')) {
        setNeedsVerification(true)
      }
    } finally {
      setBusy(false)
    }
  }

  const resendVerification = async () => {
    setBusy(true)
    setResendMessage('')
    try {
      const payload = await api.post('/api/auth/resend-verification', { email })
      setResendMessage(payload.message)
    } catch (err) {
      setError(err.message)
    } finally {
      setBusy(false)
    }
  }

  if (registeredMessage) {
    return <p className="step-text">{registeredMessage}</p>
  }

  return (
    <form onSubmit={submit} className="flow-step" style={{ display: 'flex', flexDirection: 'column', gap: 10 }}>
      <label>
        {t('authForm.email')}
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} required autoFocus />
      </label>
      <label>
        {t('authForm.password')}
        <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} required minLength={8} />
      </label>
      {error && <p className="step-text error-text">{error}</p>}
      {needsVerification && (
        <button type="button" className="ghost-btn" onClick={resendVerification} disabled={busy}>
          {t('authForm.resendVerification')}
        </button>
      )}
      {resendMessage && <p className="step-text">{resendMessage}</p>}
      <button type="submit" disabled={busy}>
        {busy ? t('authForm.pleaseWait') : mode === 'login' ? t('authForm.login') : t('authForm.register')}
      </button>
      <button type="button" className="ghost-btn" onClick={() => setMode(mode === 'login' ? 'register' : 'login')}>
        {mode === 'login' ? t('authForm.needAccount') : t('authForm.haveAccount')}
      </button>
    </form>
  )
}

export default AuthForm
