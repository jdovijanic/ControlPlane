import { useEffect, useRef, useState } from 'react'
import { useLanguage } from '../i18n/LanguageContext.jsx'

// Polls a deployment's status every 2s for as long as deploymentId is set.
// onSuccess is called on every "success" tick (not just the first) to match
// the original wizard's behavior of repeatedly refreshing the service record.
export function useDeploymentStatus(api, deploymentId, onSuccess, appendActivity) {
  const { t } = useLanguage()
  const [status, setStatus] = useState('')
  const [error, setError] = useState('')
  const lastLogged = useRef('')

  useEffect(() => {
    if (!deploymentId) {
      return
    }

    let disposed = false
    let intervalId

    const tick = async () => {
      if (disposed) return
      try {
        const deployment = await api.get(`/api/deployments/${deploymentId}`)
        setStatus(deployment.status)
        setError(deployment.error || '')

        if (lastLogged.current !== deployment.status) {
          appendActivity(t('hooks.deploymentStatus', { status: deployment.status }))
          lastLogged.current = deployment.status
        }

        if (deployment.status === 'success') {
          await onSuccess()
        }
      } catch (err) {
        if (disposed) return
        appendActivity(t('hooks.statusPollingFailed', { error: err.message }))
        // The record is gone for good (pruned from history, or reverted-away) -
        // retrying forever would just spam the same error every 2s.
        if (err.status === 404) {
          window.clearInterval(intervalId)
        }
      }
    }

    tick()
    intervalId = window.setInterval(tick, 2000)
    return () => {
      disposed = true
      window.clearInterval(intervalId)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [deploymentId, api])

  const reset = () => {
    setStatus('')
    setError('')
    lastLogged.current = ''
  }

  return { status, error, reset }
}
