// Plain JS API client - no React here on purpose. Keeping fetch/JSON
// plumbing separate from hooks makes both easier to read and test in isolation.
export function createApiClient(baseUrl, authToken) {
  const normalizedBaseUrl = baseUrl.trim().replace(/\/$/, '')

  const request = async (method, path, body, extraHeaders) => {
    const requestUrl = normalizedBaseUrl ? `${normalizedBaseUrl}${path}` : path
    const authHeaders = authToken ? { Authorization: `Bearer ${authToken}` } : {}
    const options = { method, headers: { ...authHeaders, ...(extraHeaders || {}) } }

    if (body) {
      options.headers['Content-Type'] = 'application/json'
      options.body = JSON.stringify(body)
    }

    const response = await fetch(requestUrl, options)
    const text = await response.text()
    const parsed = text ? JSON.parse(text) : {}

    if (!response.ok) {
      const error = new Error(parsed.message || `Request failed: ${response.status}`)
      error.status = response.status
      throw error
    }

    return parsed
  }

  return {
    get: (path, extraHeaders) => request('GET', path, null, extraHeaders),
    post: (path, body) => request('POST', path, body),
    put: (path, body) => request('PUT', path, body),
    delete: (path) => request('DELETE', path, null),
  }
}
