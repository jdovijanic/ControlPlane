import { useMemo } from 'react'
import { createApiClient } from '../api.js'

// Recreates the API client only when baseUrl/authToken actually change, so
// effects that depend on it don't refire on every unrelated re-render.
export function useApiClient(baseUrl, authToken) {
  return useMemo(() => createApiClient(baseUrl, authToken), [baseUrl, authToken])
}
