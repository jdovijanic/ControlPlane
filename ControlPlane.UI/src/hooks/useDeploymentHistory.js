import { useCallback, useEffect, useState } from 'react'
import { useLanguage } from '../i18n/LanguageContext.jsx'

// Loads a service's recent deployments (server keeps only the last few) and
// exposes a revert action that swaps the live build without rebuilding it.
export function useDeploymentHistory(api, serviceId, appendActivity) {
  const { t } = useLanguage()
  const [deployments, setDeployments] = useState([])
  const [revertingId, setRevertingId] = useState('')

  const refresh = useCallback(async () => {
    if (!serviceId) {
      setDeployments([])
      return
    }
    try {
      const list = await api.get(`/api/services/${serviceId}/deployments`)
      setDeployments(list)
    } catch (err) {
      appendActivity(t('hooks.deployHistoryLoadFailed', { error: err.message }))
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api, serviceId])

  useEffect(() => {
    refresh()
  }, [refresh])

  const revert = async (deploymentId) => {
    setRevertingId(deploymentId)
    try {
      await api.post(`/api/deployments/${deploymentId}/revert`, {})
      appendActivity(t('hooks.reverted', { id: deploymentId }))
      await refresh()
    } catch (err) {
      appendActivity(t('hooks.revertFailed', { error: err.message }))
    } finally {
      setRevertingId('')
    }
  }

  return { deployments, revertingId, revert, refresh }
}
