// Tiny hand-rolled "router" - reads window.location once per render.
// No React Router here since the app only ever has two pages.
export function usePageRoute() {
  const query = new URLSearchParams(window.location.search)
  const initialOAuthCode = query.get('code') || ''
  const isOAuthCallback = !!initialOAuthCode

  const normalizedPath = window.location.pathname.replace(/\/+$/, '').toLowerCase() || '/'
  const isAdminSetupPage = normalizedPath === '/admin/setup'
  const isCliLoginPage = normalizedPath === '/cli-login'
  const cliSessionId = query.get('session') || ''
  const isVerifyEmailPage = normalizedPath === '/verify-email'
  const verifyToken = query.get('token') || ''

  return {
    initialOAuthCode,
    isOAuthCallback,
    isAdminSetupPage,
    isCliLoginPage,
    cliSessionId,
    isVerifyEmailPage,
    verifyToken,
  }
}
