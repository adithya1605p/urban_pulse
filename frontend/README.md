# UrbanPulse frontend

For the shared root `.env`, use the [local startup guide](../README.md). The [integration audit](../backend/docs/hyderabad-integration-audit.md) lists pending role and notification work.

Run the Go API from `backend/` with `go run ./cmd/api`. In `frontend/`, use Bun 1.3.14.

```powershell
bun install --frozen-lockfile --ignore-scripts
bun run dev
```

Open `http://127.0.0.1:3000`. Vite forwards relative `/api/v1` requests to the Go API at `http://127.0.0.1:8080`. If you used another Go listener, set `URBANPULSE_API_TARGET` in the shell before starting Vite. `bun run preview` uses the same proxy for a local built-app smoke test.

The default UI uses the backend's public overview and station history. The map plots catalog coordinates and shows reference stations while verification is pending. It does not use synthetic telemetry when the API is unavailable. Mock operator and DEMO screens remain available for local design review with `VITE_ENABLE_PROTOTYPE=true` in the development server.

Use `bun run lint` and `bun run build` to check the frontend. The production bundle is static. The public HTTPS edge serves this bundle and proxies `/api/v1/` to the private Go API. See [application release and AWS handoff](../backend/docs/application-release.md).
