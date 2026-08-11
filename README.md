# ControlPlane

A self-hosted, minimal Platform-as-a-Service (PaaS) for shipping frontend apps with zero backend
boilerplate. Connect a GitHub repository (or paste a git URL), click deploy, and get a live URL
backed by its own dedicated [PocketBase](https://pocketbase.io/) instance — no servers to
provision, no database to configure.

> Built as an exploration of self-hosted deployment platforms (think a tiny Render/Vercel),
> with an emphasis on a small, readable codebase over feature breadth.

![Go](https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white)
![React](https://img.shields.io/badge/React-61DAFB?logo=react&logoColor=black)
![Vite](https://img.shields.io/badge/Vite-646CFF?logo=vite&logoColor=white)
![JavaScript](https://img.shields.io/badge/JavaScript-F7DF1E?logo=javascript&logoColor=black)
![PocketBase](https://img.shields.io/badge/PocketBase-B8DBE4?logo=pocketbase&logoColor=black)
![SQLite](https://img.shields.io/badge/SQLite-003B57?logo=sqlite&logoColor=white)
![GitHub OAuth](https://img.shields.io/badge/GitHub_OAuth-181717?logo=github&logoColor=white)

## Why

Most small projects don't need a hand-rolled backend — they need a place to put their data and
a way to authenticate users. PocketBase already solves that in a single embeddable binary
(SQLite + REST API + realtime subscriptions + auth + an admin UI). ControlPlane automates the
part PocketBase doesn't do: spinning up an isolated instance per project, building the developer's
frontend, wiring the two together, and serving the result.

## How it works

```
                 ┌──────────────────────┐
   Browser ────► │  ControlPlane UI      │  (React + Vite)
                 │  Deploy Wizard        │
                 └───────────┬───────────┘
                             │ REST (JSON)
                             ▼
                 ┌──────────────────────┐
                 │  ControlPlane Server  │  (Go)
                 │  - project/service/   │
                 │    deployment state   │
                 │  - GitHub OAuth       │
                 │  - PocketBase process │
                 │    supervisor         │
                 │  - git clone + build  │
                 │    + static hosting   │
                 └─────┬────────────┬────┘
                       │            │
           spawns      │            │  git clone / npm build
                       ▼            ▼
           ┌────────────────┐   ┌────────────────────┐
           │  PocketBase     │   │  Built frontend      │
           │  (per project)  │   │  served on its own   │
           │  backend + DB   │   │  port (SPA fallback) │
           └────────────────┘   └────────────────────┘
```

1. **Create a project** — the server allocates a free port, downloads (and caches) the
   PocketBase binary on first use, creates a superuser, and starts a dedicated PocketBase
   process for that project.
2. **Connect a repository** — either via GitHub OAuth (pick from your repos) or by pasting any
   git URL directly.
3. **Deploy** — the server shallow-clones the repo, writes a `.env` file pointing at the
   project's PocketBase URL (`VITE_POCKETBASE_URL`, `REACT_APP_POCKETBASE_URL`,
   `NEXT_PUBLIC_POCKETBASE_URL`, ...), runs `npm install && npm run build`, and serves the
   build output (`dist`/`build`/`out`) on a stable port with SPA-friendly routing.
4. **Redeploy** — pushing new commits and re-triggering a deploy swaps the served build in
   place; the public URL never changes.

### Custom backend logic (PocketBase JS hooks)

If a repository has a `pb_hooks/` folder at its root, ControlPlane copies it into the project's
PocketBase instance on every deploy and restarts the process to pick up the change. This lets
users write actual backend logic — custom routes, record hooks, scheduled jobs — as plain
[PocketBase JS hooks](https://pocketbase.io/docs/js-overview/), without ControlPlane needing to
know anything about it:

```js
// pb_hooks/main.pb.js
routerAdd("GET", "/hello", (e) => {
  return e.json(200, { message: "hello from my own backend code" })
})
```

Each project's hooks are isolated — PocketBase auto-discovers `pb_hooks` as a sibling of its data
directory, so every project gets its own folder and one project's hooks can never leak into
another's.

### PocketBase admin access

Every project already has a full PocketBase admin dashboard (collections, records, auth, API
rules, logs, backups — everything PocketBase itself ships), but nobody has to see or type the
auto-generated superuser password to use it. Clicking "Open PocketBase Admin" in the wizard calls
`POST /api/projects/{id}/pocketbase-sso`, which authenticates as that project's superuser
server-side and hands back a one-time link into a small bridge page (served from the project's own
`pb_public` folder) that logs the browser tab straight into `/_/`, already signed in.

## Tech stack

| Layer | Technology |
|---|---|
| Control-plane server | Go (standard library `net/http`, no framework) |
| Backend-as-a-service | [PocketBase](https://pocketbase.io/) (one process per project) |
| Frontend (wizard UI) | React + Vite |
| Source control integration | GitHub OAuth Apps |
| State persistence | JSON file on disk (no external database for the control plane itself) |

No Docker, no Postgres, no message broker — the control plane manages plain OS processes and
files, which keeps the whole thing runnable with just `go run` and `npm run dev`.

## Project structure

```
go-worker/            Go control-plane server (HTTP API + PocketBase + deploy pipeline)
  main.go             HTTP routes, request handlers
  state.go            Project/Service/Deployment models, JSON-backed store
  pocketbase.go       Downloads, starts, and supervises per-project PocketBase processes
  pbsso.go            One-time login link into a project's PocketBase admin UI
  deploy.go           git clone -> sync pb_hooks -> npm build -> static file serving
  github.go           GitHub OAuth (authorize, token exchange, repo listing)
  util.go             Small process/filesystem helpers

ControlPlane.UI/       React + Vite deploy wizard
  src/App.jsx          Project creation, GitHub connect, deploy, and status polling UI
```

## Getting started

### Prerequisites

- Go 1.22+
- Node.js + npm
- git

### Run the server

```bash
cd go-worker
go run .
```

The server listens on `http://127.0.0.1:5035`. On first project creation it downloads the
PocketBase binary automatically and caches it under the runtime root (configurable via
`CONTROL_PLANE_RUNTIME_ROOT`, defaults to a local `controlplane-runtimes` directory).

### Run the UI

```bash
cd ControlPlane.UI
npm install
npm run dev
```

Open `http://localhost:5173`. The dev server proxies `/api/*` to the Go server.

### (Optional) Enable GitHub login

1. Create a GitHub OAuth App at [github.com/settings/developers](https://github.com/settings/developers).
   Set the Authorization callback URL to the wizard's URL (e.g. `http://localhost:5173/`).
2. Open `http://localhost:5173/admin/setup` and enter the Client ID and Client Secret.

Without this step, you can still deploy by pasting a git URL manually in the wizard.

## API overview

| Endpoint | Description |
|---|---|
| `POST /api/projects` | Create a project; starts a dedicated PocketBase instance |
| `GET /api/projects/{id}` | Fetch a project, including its PocketBase connection info |
| `POST /api/services` | Register a deployable repository for a project |
| `POST /api/deployments` | Trigger a build + deploy for a service (async) |
| `GET /api/deployments/{id}` | Poll deployment status (`queued`/`running`/`success`/`failed`) |
| `POST /api/projects/{id}/pocketbase-sso` | One-time link that logs the browser straight into that project's PocketBase admin UI |
| `GET /api/platform/github-config` / `PUT ...` | Read/configure the platform's GitHub OAuth App |
| `GET /api/github/oauth-url` | Build the GitHub authorize URL |
| `POST /api/github/oauth/exchange` | Exchange an OAuth code for an access token |
| `GET /api/github/oauth/repositories` | List the authenticated user's repositories |
