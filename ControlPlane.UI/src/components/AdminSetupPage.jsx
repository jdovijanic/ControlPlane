import { useState } from 'react'
import Header from './Header.jsx'
import { useLanguage } from '../i18n/LanguageContext.jsx'

// Note: the parent remounts this component (via a `key` prop) once the
// GitHub config finishes loading, so this initializer always sees the
// correct oauthClientId on first render - no effect needed to "sync" it in.
function AdminSetupPage({ githubConfig, saving, onSave, smtpConfig, smtpSaving, onSaveSmtp }) {
  const { t } = useLanguage()
  const [form, setForm] = useState({ oauthClientId: githubConfig.oauthClientId || '', oauthClientSecret: '' })
  const [smtpForm, setSmtpForm] = useState({
    host: smtpConfig.host || '',
    port: smtpConfig.port || 587,
    username: smtpConfig.username || '',
    password: '',
    fromAddress: smtpConfig.fromAddress || '',
  })

  const handleSave = async () => {
    try {
      await onSave(form.oauthClientId, form.oauthClientSecret)
      setForm((prev) => ({ ...prev, oauthClientSecret: '' }))
    } catch {
      // failure is already logged to the activity feed by the hook
    }
  }

  const handleSaveSmtp = async () => {
    try {
      await onSaveSmtp(smtpForm)
      setSmtpForm((prev) => ({ ...prev, password: '' }))
    } catch {
      // failure is already logged to the activity feed by the hook
    }
  }

  return (
    <div className="app-shell">
      <div className="bg-layer" aria-hidden="true"></div>
      <Header
        eyebrow={t('adminSetup.eyebrow')}
        title={t('adminSetup.title')}
        subtitle={t('adminSetup.subtitle')}
      />

      <main className="main-grid">
        <section className="card workflow-card">
          <div className="section-head">
            <h2>{t('adminSetup.githubOAuthConfig')}</h2>
            <p>{t('adminSetup.status', { status: githubConfig.isOAuthReady ? t('adminSetup.ready') : t('adminSetup.notReady') })}</p>
          </div>
          <article className="flow-step">
            <div className="fields-grid">
              <label>
                {t('adminSetup.oauthClientId')}
                <input
                  type="text"
                  value={form.oauthClientId}
                  onChange={(e) => setForm((p) => ({ ...p, oauthClientId: e.target.value }))}
                  placeholder="Iv23..."
                />
              </label>
              <label>
                {t('adminSetup.oauthClientSecret')}
                <input
                  type="password"
                  value={form.oauthClientSecret}
                  onChange={(e) => setForm((p) => ({ ...p, oauthClientSecret: e.target.value }))}
                  placeholder={t('adminSetup.pasteOnce')}
                />
              </label>
            </div>
            <div className="deploy-actions">
              <button type="button" onClick={handleSave} disabled={saving}>
                {saving ? t('adminSetup.saving') : t('adminSetup.saveOAuthConfig')}
              </button>
              <a className="inline-link" href="/">{t('adminSetup.backToWizard')}</a>
            </div>
            <p className="step-text">
              {t('adminSetup.currentOAuth', {
                clientId: githubConfig.oauthClientId || '-',
                secretStatus: githubConfig.hasOAuthClientSecret ? t('adminSetup.set') : t('adminSetup.missing'),
              })}
            </p>
            <p className="step-text">
              {t('adminSetup.githubAppHelp', { origin: window.location.origin })}
            </p>
          </article>
        </section>

        <section className="card workflow-card">
          <div className="section-head">
            <h2>{t('adminSetup.smtpConfig')}</h2>
            <p>{t('adminSetup.status', { status: smtpConfig.isSMTPReady ? t('adminSetup.ready') : t('adminSetup.smtpNotReady') })}</p>
          </div>
          <article className="flow-step">
            <div className="fields-grid">
              <label>
                {t('adminSetup.smtpHost')}
                <input
                  type="text"
                  value={smtpForm.host}
                  onChange={(e) => setSmtpForm((p) => ({ ...p, host: e.target.value }))}
                  placeholder="smtp.resend.com"
                />
              </label>
              <label>
                {t('adminSetup.smtpPort')}
                <input
                  type="number"
                  value={smtpForm.port}
                  onChange={(e) => setSmtpForm((p) => ({ ...p, port: Number(e.target.value) }))}
                  placeholder="587"
                />
              </label>
              <label>
                {t('adminSetup.username')}
                <input
                  type="text"
                  value={smtpForm.username}
                  onChange={(e) => setSmtpForm((p) => ({ ...p, username: e.target.value }))}
                  placeholder="resend"
                />
              </label>
              <label>
                {t('authForm.password')}
                <input
                  type="password"
                  value={smtpForm.password}
                  onChange={(e) => setSmtpForm((p) => ({ ...p, password: e.target.value }))}
                  placeholder="Resend API key (re_...)"
                />
              </label>
              <label>
                {t('adminSetup.fromAddress')}
                <input
                  type="email"
                  value={smtpForm.fromAddress}
                  onChange={(e) => setSmtpForm((p) => ({ ...p, fromAddress: e.target.value }))}
                  placeholder="noreply@yourdomain.com"
                />
              </label>
            </div>
            <div className="deploy-actions">
              <button type="button" onClick={handleSaveSmtp} disabled={smtpSaving}>
                {smtpSaving ? t('adminSetup.saving') : t('adminSetup.saveSmtpConfig')}
              </button>
            </div>
            <p className="step-text">
              {t('adminSetup.currentSmtp', {
                host: smtpConfig.host || '-',
                port: smtpConfig.port || '-',
                passwordStatus: smtpConfig.hasPassword ? t('adminSetup.set') : t('adminSetup.missing'),
              })}
            </p>
            <p className="step-text">
              {t('adminSetup.resendHelp')}
            </p>
          </article>
        </section>
      </main>
    </div>
  )
}

export default AdminSetupPage
