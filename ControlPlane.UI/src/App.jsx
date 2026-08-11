import { useEffect, useState } from 'react'
import './App.css'
import { useLanguage } from './i18n/LanguageContext.jsx'

import { usePageRoute } from './hooks/usePageRoute.js'
import { useApiClient } from './hooks/useApiClient.js'
import { useActivityLog } from './hooks/useActivityLog.js'
import { usePlatformGithubConfig } from './hooks/usePlatformGithubConfig.js'
import { usePlatformSmtpConfig } from './hooks/usePlatformSmtpConfig.js'
import { useGithubOAuth } from './hooks/useGithubOAuth.js'
import { useDeploymentStatus } from './hooks/useDeploymentStatus.js'
import { useDeploymentHistory } from './hooks/useDeploymentHistory.js'
import { useProjects } from './hooks/useProjects.js'

import Header from './components/Header.jsx'
import ActivityLog from './components/ActivityLog.jsx'
import HooksInfo from './components/HooksInfo.jsx'
import AdminSetupPage from './components/AdminSetupPage.jsx'
import AuthGate from './components/AuthGate.jsx'
import CliLoginPage from './components/CliLoginPage.jsx'
import VerifyEmailPage from './components/VerifyEmailPage.jsx'
import ProjectDashboard from './components/ProjectDashboard.jsx'
import ConnectRepoStep from './components/steps/ConnectRepoStep.jsx'
import ChooseRepoStep from './components/steps/ChooseRepoStep.jsx'
import DeployStep from './components/steps/DeployStep.jsx'

const AUTH_TOKEN_KEY = 'cp.authToken'

function App() {
  const { t } = useLanguage()
  const {
    initialOAuthCode,
    isOAuthCallback,
    isAdminSetupPage,
    isCliLoginPage,
    cliSessionId,
    isVerifyEmailPage,
    verifyToken,
  } = usePageRoute()

  const [baseUrl, setBaseUrl] = useState('')
  const [authToken, setAuthToken] = useState(() => localStorage.getItem(AUTH_TOKEN_KEY) || '')
  const [authUser, setAuthUser] = useState(null)
  const [authChecked, setAuthChecked] = useState(false)
  const api = useApiClient(baseUrl, authToken)
  const { activity, appendActivity } = useActivityLog()

  // Validate a persisted token on load (and whenever baseUrl/token change) -
  // clears it if the server no longer accepts it (expired/revoked).
  useEffect(() => {
    if (!authToken) {
      setAuthUser(null)
      setAuthChecked(true)
      return
    }
    let cancelled = false
    api
      .get('/api/auth/me')
      .then((user) => {
        if (!cancelled) setAuthUser(user)
      })
      .catch(() => {
        if (!cancelled) {
          localStorage.removeItem(AUTH_TOKEN_KEY)
          setAuthToken('')
          setAuthUser(null)
        }
      })
      .finally(() => {
        if (!cancelled) setAuthChecked(true)
      })
    return () => {
      cancelled = true
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [authToken, baseUrl])

  const handleAuthenticated = (token, user) => {
    localStorage.setItem(AUTH_TOKEN_KEY, token)
    setAuthToken(token)
    setAuthUser(user)
  }

  const handleLogout = async () => {
    try {
      await api.post('/api/auth/logout')
    } catch {
      // token may already be invalid server-side - clear local state regardless
    }
    localStorage.removeItem(AUTH_TOKEN_KEY)
    setAuthToken('')
    setAuthUser(null)
  }

  // The OAuth redirect to github.com and back wipes all React state, so the
  // in-progress project is stashed in sessionStorage before leaving and
  // restored here when we come back with a ?code= in the URL.
  const savedProject = isOAuthCallback ? JSON.parse(sessionStorage.getItem('cp.project') || 'null') : null
  // Step 0 is the project dashboard (list existing projects / start a new
  // one). Returning from the GitHub OAuth redirect skips straight back into
  // the wizard at step 2 since a project was already chosen/created before
  // leaving for github.com.
  const [step, setStep] = useState(savedProject ? 2 : 0)
  const [projectName, setProjectName] = useState('my-app')
  const [project, setProject] = useState(savedProject)

  const projectsState = useProjects(api, authUser, appendActivity)

  const githubConfigState = usePlatformGithubConfig(api, appendActivity)
  const smtpConfigState = usePlatformSmtpConfig(api, appendActivity)
  const githubOAuth = useGithubOAuth(api, appendActivity)

  const [manualRepoUrl, setManualRepoUrl] = useState('')
  const [manualBranch, setManualBranch] = useState('main')

  const [service, setService] = useState(null)
  const [deploymentId, setDeploymentId] = useState('')
  const [deletingProjectIds, setDeletingProjectIds] = useState(() => new Set())

  const deploymentHistory = useDeploymentHistory(api, service?.id, appendActivity)

  const refreshServiceAfterDeploy = async () => {
    if (!service) return null
    const refreshed = await api.get(`/api/services/${service.id}`)
    setService(refreshed)
    await deploymentHistory.refresh()
    return refreshed
  }
  const deployment = useDeploymentStatus(api, deploymentId, refreshServiceAfterDeploy, appendActivity)

  useEffect(() => {
    if (!isOAuthCallback) {
      sessionStorage.removeItem('cp.project')
    }
  }, [isOAuthCallback])

  // Once we're back from GitHub with a code (and the project survived the
  // round trip via sessionStorage), exchange it for an access token.
  // exchangeCode itself already guards against re-firing via its own refs
  // (exchangeInFlight/exchangedCode in useGithubOAuth.js), so this effect
  // must not additionally gate the success callback on a cancelled-on-cleanup
  // flag: React StrictMode's dev-mode double effect invocation calls this
  // effect's cleanup between the two invocations regardless, which would
  // otherwise discard the real (first) invocation's own successful exchange
  // and silently skip setStep(3) - same class of bug fixed in
  // VerifyEmailPage.jsx and CliLoginPage.jsx.
  useEffect(() => {
    if (!initialOAuthCode || !project) {
      return
    }

    githubOAuth
      .exchangeCode(initialOAuthCode)
      .then((didExchange) => {
        if (didExchange) {
          setStep(3)
          sessionStorage.removeItem('cp.project')
          window.history.replaceState({}, document.title, window.location.pathname)
        }
      })
      .catch((error) => {
        appendActivity(t('app.activity.githubOAuthFailed', { error: error.message }))
      })
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialOAuthCode, project])

  const createProject = async () => {
    try {
      appendActivity(t('app.activity.creatingProject'))
      const payload = await api.post('/api/projects', { name: projectName })
      setProject(payload)
      setService(null)
      appendActivity(t('app.activity.projectCreated', { url: payload.pocketBase?.url }))
      setStep(2)
      await projectsState.refresh()
    } catch (error) {
      appendActivity(t('app.activity.projectCreationFailed', { error: error.message }))
    }
  }

  // Opening a project from the dashboard jumps straight to whichever step
  // still needs doing: connect a repo if none exists yet, or the deploy
  // screen (showing the currently running instance) if one already does.
  // The revive=1 flag asks the backend to bring the project's PocketBase and
  // static server back up if they aren't already running (e.g. after a
  // backend restart) - the dashboard's own listing never does this, so
  // opening a project is the only place that pays that cost.
  const openProject = async (chosenProject) => {
    setProject(chosenProject)
    try {
      appendActivity(t('app.activity.opening', { name: chosenProject.name }))
      const services = await api.get(`/api/projects/${chosenProject.id}/services?revive=1`)
      const existingService = services[0] || null
      setService(existingService)
      setStep(existingService ? 4 : 2)
    } catch (error) {
      appendActivity(t('app.activity.openFailed', { error: error.message }))
    }
  }

  // Deletes one or more projects (single delete and "delete selected" both go
  // through this) - runs them concurrently since each is an independent
  // teardown on the backend, then refreshes the dashboard once at the end.
  const deleteProjects = async (projectIds) => {
    setDeletingProjectIds((prev) => new Set([...prev, ...projectIds]))
    try {
      const results = await Promise.allSettled(projectIds.map((id) => api.delete(`/api/projects/${id}`)))
      results.forEach((result, index) => {
        const id = projectIds[index]
        const name = projectsState.projects.find((p) => p.id === id)?.name || id
        if (result.status === 'fulfilled') {
          appendActivity(t('app.activity.deleted', { name }))
          if (project?.id === id) {
            setProject(null)
            setService(null)
            setStep(0)
          }
        } else {
          appendActivity(t('app.activity.deleteFailed', { id, error: result.reason.message }))
        }
      })
      await projectsState.refresh()
    } finally {
      setDeletingProjectIds((prev) => {
        const next = new Set(prev)
        projectIds.forEach((id) => next.delete(id))
        return next
      })
    }
  }

  const connectGithub = async () => {
    if (!project) {
      appendActivity(t('app.activity.noProjectYet'))
      return
    }
    if (githubConfigState.githubConfigChecked && !githubConfigState.githubConfig.isOAuthReady) {
      appendActivity(t('app.activity.githubUnavailable'))
      return
    }

    try {
      sessionStorage.setItem('cp.project', JSON.stringify(project))
      appendActivity(t('app.activity.redirectingGithub'))
      await githubOAuth.connect()
    } catch (error) {
      appendActivity(t('app.activity.githubConnectFailed', { error: error.message }))
    }
  }

  const createServiceFromRepoUrl = async (repoUrl, branch, name, githubAccessToken) => {
    if (!project) {
      appendActivity(t('app.activity.projectMissing'))
      return
    }
    try {
      const payload = await api.post('/api/services', {
        projectId: project.id,
        name: name || 'frontend',
        repoUrl,
        branch: branch || 'main',
        rootDirectory: '.',
        // Only present when the repo was picked via the GitHub OAuth flow -
        // lets the server auto-redeploy on new commits (see autodeploy.go).
        // Manual repo URLs have no token, so they're never auto-deployed.
        githubAccessToken,
      })
      setService(payload)
      appendActivity(t('app.activity.serviceCreated', { name: payload.name }))
      setStep(4)
    } catch (error) {
      appendActivity(t('app.activity.serviceCreationFailed', { error: error.message }))
    }
  }

  const openPocketBaseAdmin = async () => {
    if (!project) return
    try {
      appendActivity(t('app.activity.loggingIntoPocketbase'))
      const { ssoUrl } = await api.post(`/api/projects/${project.id}/pocketbase-sso`)
      window.open(ssoUrl, '_blank')
    } catch (error) {
      appendActivity(t('app.activity.pocketbaseAdminFailed', { error: error.message }))
    }
  }

  const deployService = async () => {
    if (!service) {
      appendActivity(t('app.activity.serviceMissing'))
      return
    }
    try {
      const payload = await api.post('/api/deployments', { serviceId: service.id })
      setDeploymentId(payload.id)
      deployment.reset()
      appendActivity(t('app.activity.deployStarted'))
    } catch (error) {
      appendActivity(t('app.activity.deployFailed', { error: error.message }))
    }
  }

  if (isCliLoginPage) {
    return <CliLoginPage sessionId={cliSessionId} />
  }

  if (isVerifyEmailPage) {
    return <VerifyEmailPage token={verifyToken} onAuthenticated={handleAuthenticated} />
  }

  if (isAdminSetupPage) {
    return (
      <AdminSetupPage
        key={githubConfigState.githubConfigChecked && smtpConfigState.smtpConfigChecked ? 'ready' : 'loading'}
        githubConfig={githubConfigState.githubConfig}
        saving={githubConfigState.saving}
        onSave={githubConfigState.saveConfig}
        smtpConfig={smtpConfigState.smtpConfig}
        smtpSaving={smtpConfigState.saving}
        onSaveSmtp={smtpConfigState.saveConfig}
      />
    )
  }

  if (!authChecked) {
    return null
  }

  if (!authUser) {
    return <AuthGate api={api} onAuthenticated={handleAuthenticated} />
  }

  const isDeploying = deployment.status === 'queued' || deployment.status === 'running'

  return (
    <div className="app-shell">
      <div className="bg-layer" aria-hidden="true"></div>

      <Header
        eyebrow="ControlPlane"
        title={t('app.title')}
        subtitle={t('app.subtitle')}
        onLogout={handleLogout}
      />

      <main className="main-grid">
        <section className="card workflow-card">
          <div className="section-head section-head-row">
            <h2>{step === 0 ? t('app.projects') : t('app.stepOf', { step })}</h2>
            {step > 0 && (
              <button type="button" onClick={() => setStep(0)}>
                {t('app.backToProjects')}
              </button>
            )}
          </div>

          {step === 0 && (
            <ProjectDashboard
              projects={projectsState.projects}
              servicesByProject={projectsState.servicesByProject}
              loading={projectsState.loading}
              newProjectName={projectName}
              onNewProjectNameChange={setProjectName}
              onCreateProject={createProject}
              onOpenProject={openProject}
              onDeleteProjects={deleteProjects}
              deletingIds={deletingProjectIds}
            />
          )}

          {step === 2 && (
            <ConnectRepoStep
              githubReady={githubConfigState.githubConfig.isOAuthReady}
              onConnectGithub={connectGithub}
              manualRepoUrl={manualRepoUrl}
              onManualRepoUrlChange={setManualRepoUrl}
              manualBranch={manualBranch}
              onManualBranchChange={setManualBranch}
              onUseManualUrl={() => createServiceFromRepoUrl(manualRepoUrl, manualBranch, 'frontend')}
            />
          )}

          {step === 3 && (
            <ChooseRepoStep
              loading={githubOAuth.loadingRepos}
              repositories={githubOAuth.repositories}
              onChoose={(repo) => createServiceFromRepoUrl(repo.cloneUrl, repo.defaultBranch, repo.name, githubOAuth.accessToken)}
            />
          )}

          {step === 4 && (
            <DeployStep
              status={deployment.status}
              error={deployment.error}
              publicUrl={service?.publicUrl}
              isDeploying={isDeploying}
              onDeploy={deployService}
              deployments={deploymentHistory.deployments}
              revertingId={deploymentHistory.revertingId}
              onRevert={async (id) => {
                await deploymentHistory.revert(id)
                await refreshServiceAfterDeploy()
              }}
            />
          )}
        </section>

        <section className="card side-card">
          <div className="section-head">
            <h2>{t('app.pocketbase')}</h2>
          </div>
          {project && (
            <button type="button" onClick={openPocketBaseAdmin}>
              {t('app.openPocketbaseAdmin')}
            </button>
          )}
          <HooksInfo service={service} />
          <ActivityLog activity={activity} />
        </section>
      </main>
    </div>
  )
}

export default App
