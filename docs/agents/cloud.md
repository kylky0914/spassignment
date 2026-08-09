# Cloud deploy

Concrete steps for [deploy-flow.md](./deploy-flow.md)'s Phase 2, now that the local stack is verified
working. That file has the reasoning; this one has the clicks.

**Target:** React SPA on **Cloudflare Pages**, Go API + PostgreSQL on **Render**, both free tier.

## Why this order matters

The two services need each other's address before either is fully configured:

- The frontend needs the API's URL at **build time** (`VITE_API_BASE_URL` is baked into the bundle,
  not read at runtime).
- The API needs the frontend's URL to allow it cross-origin (`CORS_ALLOWED_ORIGIN`).

Neither is known before the other exists. Break the cycle by deploying the API first with CORS
still blank (browser calls will fail until step 3), then the frontend, then loop back and fill in
the API's CORS origin once the Pages URL is real.

1. Deploy the API on Render → get its URL.
2. Deploy the frontend on Cloudflare Pages, pointed at that URL → get *its* URL.
3. Set `CORS_ALLOWED_ORIGIN` on Render to the Pages URL, redeploy the API.
4. Verify end to end.

## 1. Backend — Render

**Prerequisite:** the repo is on GitHub (`kylky0914/spassignment`) — Render deploys from a connected
repo, not a local push.

### Via Blueprint (recommended)

[`render.yaml`](../../render.yaml) at the repo root defines both the free Postgres instance and the
API web service in one file.

1. Render dashboard → **New +** → **Blueprint**.
2. Connect the `kylky0914/spassignment` repo. Render reads `render.yaml` and shows a plan: one
   PostgreSQL database (`spassignment-db`) and one web service (`spassignment-api`) from
   `api/Dockerfile`.
3. Apply it. Render provisions the database first, then builds and deploys the API — `DATABASE_URL`
   is wired automatically via the Blueprint's `fromDatabase` reference, so nothing to type there.
4. `CORS_ALLOWED_ORIGIN` deploys blank (`sync: false` in the Blueprint means Render leaves it for
   you). Leave it for now — step 3 below fills it in.
5. Once deployed, note the service URL: `https://spassignment-api.onrender.com` (Render assigns the
   exact subdomain; copy it from the dashboard).
6. Confirm it is actually up:
   ```bash
   curl -s https://spassignment-api-<your-suffix>.onrender.com/api/health
   # {"status":"ok"}
   ```
   The **first** request after a cold start takes up to a minute — see "Cold start" below. If it
   times out, wait and retry once rather than assuming something is broken.

**Render's schema can move.** If the Blueprint fails validation, the dashboard error will say why —
fix it there rather than guessing; this file was written against Render's schema as of writing, not
verified against a live deploy at review time.

### If the Blueprint doesn't work: manual setup

1. **New +** → **PostgreSQL**. Name `spassignment-db`, plan **Free**, any region. Create it, then copy
   its **Internal Connection String**.
2. **New +** → **Web Service** → connect the repo. Runtime **Docker**. Root/Dockerfile path
   `api/Dockerfile`, Docker build context `api`. Plan **Free**.
3. Environment tab → add:
   - `DATABASE_URL` = the internal connection string from step 1.
   - `CORS_ALLOWED_ORIGIN` = leave blank for now.
4. Deploy, then continue from step 5 above.

## 2. Frontend — Cloudflare Pages

1. Cloudflare dashboard → **Workers & Pages** → **Create** → **Pages** → **Connect to Git**.
2. Select the `kylky0914/spassignment` repo.
3. Build settings:

   | Setting | Value |
   |---|---|
   | Root directory | `web` |
   | Build command | `npm run build` |
   | Build output directory | `dist` |

4. Environment variables (**Production**, and **Preview** if you want preview deploys to also work):
   - `VITE_API_BASE_URL` = `https://<your-render-api-url>/api` — the Render URL from step 1.6, plus
     `/api`. No trailing slash after `/api`.
5. Deploy. Cloudflare builds and gives you a URL: `https://spassignment.pages.dev` (or your chosen
   project name).

**Client-side routing.** [`web/public/_redirects`](../../web/public/_redirects) (`/* /index.html
200`) ships in the repo already and is copied into `dist/` by the Vite build — Cloudflare Pages
picks it up automatically, so a deep link like `/assets/SS-001` or a page refresh doesn't 404. This
is the Pages equivalent of `web/nginx.conf`'s `try_files` fallback used locally.

## 3. Close the loop — set CORS on Render

1. Back on Render, open `spassignment-api` → **Environment**.
2. Set `CORS_ALLOWED_ORIGIN` to the exact Pages origin from step 2.5 — scheme + host, **no trailing
   slash**: `https://spassignment.pages.dev`.
3. Save. Render redeploys the service automatically on an environment variable change.

## 4. Verify end to end

Mirror the README's local verification, against the deployed URLs instead of `localhost`:

```bash
curl -s https://<your-render-api-url>/api/health
# {"status":"ok"}
```

Then open the Pages URL in a browser, upload `docs/take-home_assignment_kang_yang/grid_assets.csv`
through the UI, confirm the same `total=222 imported=203 rejected=19` result the README documents,
and browse to `/assets` to confirm the explorer loads, a deep link survives a refresh, and search
works. If the upload fails silently or the browser console shows a CORS error, re-check step 3 — the
origin has to match exactly (scheme, host, no trailing slash, no path).

## Environment variable summary

| Where | Variable | Value | Notes |
|---|---|---|---|
| Render (`spassignment-api`) | `DATABASE_URL` | Render Postgres internal connection string | Auto-wired by the Blueprint |
| Render (`spassignment-api`) | `PORT` | *(unset)* | Render injects this itself for Docker services — do not set it |
| Render (`spassignment-api`) | `CORS_ALLOWED_ORIGIN` | The Cloudflare Pages origin | Set after step 2, not before |
| Cloudflare Pages | `VITE_API_BASE_URL` | `https://<render-api-url>/api` | Build-time only — changing it needs a re-deploy, not just a page refresh |

Local Compose needs neither `CORS_ALLOWED_ORIGIN` nor `VITE_API_BASE_URL` set — both default to the
same-origin behaviour `nginx` already provides, per [ADR-0009](../adr/0009-local-container-topology.md).

## Known constraints of the free tier

- **Render web service cold start.** Spins down after 15 minutes idle; the next request takes
  30–60 seconds to wake it. Not defeated with a keep-alive pinger — see
  [deploy-flow.md](./deploy-flow.md) for why. Mention this next to the live link in the README rather
  than hiding it.
- **Render Postgres free-tier expiry.** Expires **30 days** after creation, then a 14-day grace
  period, then deletion. The clock starts at creation — if the review window will run past 30 days,
  either recreate the database closer to when it is needed, or switch to **Neon**
  (`docs/agents/deploy-flow.md`'s recorded fallback: free plan does not expire, 0.5 GB storage,
  100 compute-hours/month, scale-to-zero after 5 minutes idle). Swapping providers only touches
  `DATABASE_URL` — nothing else in this deploy changes.
- **One free Postgres per Render account.** Plan around this if the account is shared with other
  projects.

## Rollback / teardown

- Render: delete the web service and the database from their respective dashboards. Deleting the
  database is irreversible past its retention window — see the expiry note above.
- Cloudflare Pages: delete the project from **Workers & Pages**. This does not affect the GitHub repo.
- Neither deletion touches `main`/`staging`/`implementation` or any other git branch — this is
  infrastructure, not code.

## Updating the README once deployed

Once both URLs are live, add a line near the top of `README.md` linking to the hosted app, with the
cold-start caveat stated plainly (`docs/agents/deploy-flow.md`'s explicit instruction: "a line beside
the link... reads as awareness rather than a defect"). Not done in this file since the actual URLs
don't exist until you deploy them.
