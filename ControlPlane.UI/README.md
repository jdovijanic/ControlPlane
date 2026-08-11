# ControlPlane.UI

The frontend for ControlPlane — a deploy wizard that talks to the Go control-plane API.

See the [project root README](../README.md) for the full architecture and setup instructions.

## Local development

```bash
npm install
npm run dev
```

This starts Vite on `http://localhost:5173` and proxies `/api/*` requests to `http://localhost:5035`
(the Go server). You can also point it at a different API by typing a base URL into the
"API Base URL" field in the header.

## Build

```bash
npm run build
```
