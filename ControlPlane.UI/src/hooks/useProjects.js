import { useCallback, useEffect, useState } from 'react'
import { useLanguage } from '../i18n/LanguageContext.jsx'

// Loads every project owned by the logged-in user, plus (per project) the
// services already deployed to it - so the dashboard can show what's running
// without the user having to re-run the create-project wizard for work
// they've already done.
export function useProjects(api, authUser, appendActivity) {
  const { t } = useLanguage()
  const [projects, setProjects] = useState([])
  const [servicesByProject, setServicesByProject] = useState({})
  const [loading, setLoading] = useState(true)

  const refresh = useCallback(async () => {
    if (!authUser) {
      setProjects([])
      setServicesByProject({})
      setLoading(false)
      return
    }
    setLoading(true)
    try {
      const list = await api.get('/api/projects')
      setProjects(list)

      const entries = await Promise.all(
        list.map(async (project) => {
          try {
            const services = await api.get(`/api/projects/${project.id}/services`)
            return [project.id, services]
          } catch {
            return [project.id, []]
          }
        }),
      )
      setServicesByProject(Object.fromEntries(entries))
    } catch (err) {
      appendActivity(t('hooks.projectsLoadFailed', { error: err.message }))
    } finally {
      setLoading(false)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [api, authUser])

  useEffect(() => {
    refresh()
  }, [refresh])

  return { projects, servicesByProject, loading, refresh }
}
