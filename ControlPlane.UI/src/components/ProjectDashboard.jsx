import { useState } from 'react'
import ConfirmDialog from './ConfirmDialog.jsx'
import { useLanguage } from '../i18n/LanguageContext.jsx'

function ProjectDashboard({
  projects,
  servicesByProject,
  loading,
  newProjectName,
  onNewProjectNameChange,
  onCreateProject,
  onOpenProject,
  onDeleteProjects,
  deletingIds,
}) {
  const { t } = useLanguage()
  const [selectMode, setSelectMode] = useState(false)
  const [selectedIds, setSelectedIds] = useState(() => new Set())
  const [pendingDelete, setPendingDelete] = useState(null) // { ids: string[], label: string } | null

  const toggleSelectMode = () => {
    setSelectMode((prev) => !prev)
    setSelectedIds(new Set())
  }

  const toggleSelected = (projectId) => {
    setSelectedIds((prev) => {
      const next = new Set(prev)
      if (next.has(projectId)) {
        next.delete(projectId)
      } else {
        next.add(projectId)
      }
      return next
    })
  }

  const requestDelete = (project) => {
    setPendingDelete({ ids: [project.id], label: t('projectDashboard.projectLabel', { name: project.name }) })
  }

  const requestDeleteSelected = () => {
    setPendingDelete({
      ids: [...selectedIds],
      label: t('projectDashboard.selectedLabel', { count: selectedIds.size, plural: selectedIds.size === 1 ? '' : 'a' }),
    })
  }

  const requestDeleteAll = () => {
    setPendingDelete({
      ids: projects.map((project) => project.id),
      label: t('projectDashboard.allLabel', { count: projects.length, plural: projects.length === 1 ? '' : 'a' }),
    })
  }

  const confirmDelete = async () => {
    const ids = pendingDelete.ids
    setPendingDelete(null)
    await onDeleteProjects(ids)
    setSelectedIds((prev) => {
      const next = new Set(prev)
      ids.forEach((id) => next.delete(id))
      return next
    })
  }

  return (
    <article className="flow-step">
      <h3>{t('projectDashboard.yourProjects')}</h3>
      <p className="step-text">{t('projectDashboard.intro')}</p>

      <label>
        {t('projectDashboard.newProjectName')}
        <input type="text" value={newProjectName} onChange={(e) => onNewProjectNameChange(e.target.value)} />
      </label>
      <button type="button" onClick={onCreateProject}>{t('projectDashboard.createProject')}</button>

      {loading && <p className="step-text">{t('projectDashboard.loading')}</p>}

      {!loading && projects.length === 0 && <p className="step-text">{t('projectDashboard.none')}</p>}

      {!loading && projects.length > 0 && (
        <>
          <div className="dashboard-toolbar">
            <button type="button" className="ghost-button" onClick={toggleSelectMode}>
              {selectMode ? t('projectDashboard.cancel') : t('projectDashboard.select')}
            </button>
            {selectMode && selectedIds.size > 0 && (
              <button type="button" className="danger-button" onClick={requestDeleteSelected}>
                {t('projectDashboard.deleteSelected', { count: selectedIds.size })}
              </button>
            )}
            <button type="button" className="danger-button" onClick={requestDeleteAll}>
              {t('projectDashboard.deleteAll')}
            </button>
          </div>

          <div className="repo-list">
            {projects.map((project) => {
              const services = servicesByProject[project.id] || []
              const live = services.find((service) => service.publicUrl)
              const isDeleting = deletingIds.has(project.id)
              return (
                <div className="project-row" key={project.id}>
                  {selectMode && (
                    <input
                      type="checkbox"
                      checked={selectedIds.has(project.id)}
                      onChange={() => toggleSelected(project.id)}
                      aria-label={t('projectDashboard.selectAria', { name: project.name })}
                    />
                  )}
                  <button type="button" className="repo-item" onClick={() => onOpenProject(project)}>
                    <strong>{project.name}</strong>
                    <span>
                      {live
                        ? t('projectDashboard.runningAt', { url: live.publicUrl })
                        : services.length > 0
                          ? t('projectDashboard.noLiveDeployment')
                          : t('projectDashboard.noServiceConnected')}
                    </span>
                  </button>
                  {!selectMode && (
                    <button
                      type="button"
                      className="danger-button"
                      disabled={isDeleting}
                      onClick={() => requestDelete(project)}
                    >
                      {isDeleting ? t('projectDashboard.deleting') : t('projectDashboard.delete')}
                    </button>
                  )}
                </div>
              )
            })}
          </div>
        </>
      )}

      <ConfirmDialog
        open={!!pendingDelete}
        title={t('projectDashboard.deleteProjectTitle')}
        message={pendingDelete ? t('projectDashboard.deleteProjectMessage', { label: pendingDelete.label }) : ''}
        confirmLabel={t('projectDashboard.delete')}
        onConfirm={confirmDelete}
        onCancel={() => setPendingDelete(null)}
      />
    </article>
  )
}

export default ProjectDashboard
