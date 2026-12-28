# Public demo deployment (VM + Vercel)

A small public deployment of InferMesh: the **gateway on one VM** behind HTTPS, the **web UI on Vercel**. It runs the
**mock backend**: two mock engines with different configured per-token delays (`mock-a` 20 ms, `mock-b` 60 ms). There is no
model and no GPU, replies are canned, and the latencies are configured delays. Nothing here measures real inference
performance. The point is a live link that shows routing, pinning, streaming over SSE and WebSocket, health and the
request log working against the real gateway.

```
 browser ──► Vercel (frontend/, static)
    │
    └──► https://<SITE_ADDRESS>  ──► Caddy (HTTPS, only /v1/* /healthz /readyz) ──► gateway ──► mock-a, mock-b
                                                                              └─ optional: Kafka ► consumer, Prometheus, Grafana
```

## What was verified, and where

| Check | Result |
|---|---|
| `deploy/vm` stack on a laptop with Docker (linux/arm64 images, Caddy over plain HTTP) | Run. `deploy/vm/smoke.sh` passes; SSE tokens arrive incrementally through Caddy; WebSocket works; `/metrics` and other paths are 404; bodies over 64 KB get 413 |
| `--profile observability` (Kafka, consumer, Prometheus, Grafana) | Run. Prometheus scrapes gateway and consumer, the consumer counted the events, Grafana answers on loopback only |
| Production UI build against that stack from a different origin (direct calls with CORS, no Vite proxy) | Run in Chromium: SSE, WebSocket and non-streaming each returned a reply, 0 console errors |
| A real VM: Oracle Cloud Always Free `VM.Standard.E2.1.Micro` (1 GB RAM, x86/amd64, Ubuntu 24.04, US East), base stack (gateway + Caddy) with 2 GB swap added | Run. The gateway image built on the VM in about 68 s, no out-of-memory kill; both containers came up, the gateway healthy |
| Automatic HTTPS certificate (Let's Encrypt via Caddy, `<ip-with-dashes>.sslip.io` hostname), cloud security list (80/443) and the OS firewall rule ordering | Run. `smoke.sh` run from a laptop over the internet against the VM: all 8 checks pass |
| UI on Vercel with a custom domain, calling the VM gateway cross-origin | Run. Headless Chromium against the live URL: no mock banner, `mock-a`/`mock-b` listed, SSE, WebSocket and non-streaming each returned a reply, 0 console errors, only the UI and gateway hosts contacted |
| The 2 OCPU / 12 GB ARM (Ampere A1) shape | **Not obtained.** "Out of host capacity" in all three availability domains, also at 1 OCPU / 6 GB, so the `E2.1.Micro` was used. The ARM path was only exercised on a laptop (arm64 images) |
| `--profile observability` on the VM | **Not run there.** Skipped because the VM has 1 GB of RAM. It was run on a laptop (row above) |
| Behaviour under sustained load or abuse on the public VM | **Not tested.** Limits (queue, timeouts, body cap) are configured and were exercised functionally, not load-tested |

## 1. The VM

Anything that runs Docker works. A free option is Oracle Cloud Always Free (an Ampere ARM VM); check the provider's
current free-tier limits yourself, they change. The images are multi-arch: the stack was run on arm64 on a laptop and on amd64 on the
`E2.1.Micro` (the ARM shape had no capacity when tried, so that exact combination was not run). On a 1 GB VM, add swap before
building the image: `sudo fallocate -l 2G /swapfile && sudo chmod 600 /swapfile && sudo mkswap /swapfile && sudo swapon /swapfile`.

- **Size:** the base stack (gateway + Caddy) needs well under 512 MB. The `observability` profile adds Kafka, Prometheus and
  Grafana and needs roughly 2 GB free, so skip it on a 1 GB VM.
- **Network:** open inbound TCP 80 and 443 in the provider's firewall (and the OS firewall if it has one; some cloud images
  ship restrictive default rules). Do **not** open 3000 or 9090.
- **Hostname:** HTTPS needs a name. With no domain, use `<ip with dashes>.sslip.io`, for example `gw.203-0-113-10.sslip.io`
  for 203.0.113.10 (it resolves to that IP). Caddy obtains a Let's Encrypt certificate for it on first start, which needs
  ports 80 and 443 reachable.

```bash
# on the VM, with Docker and the compose plugin installed
git clone https://github.com/rathodpratham15/infermesh && cd infermesh/deploy/vm     # the repo is public, no credentials needed
cp env.example .env && $EDITOR .env      # SITE_ADDRESS, CORS_ALLOWED_ORIGINS, WS_ALLOWED_ORIGINS
docker compose up -d --build              # gateway + Caddy
docker compose --profile observability up -d     # optional: also set KAFKA_BROKERS=kafka:9092 in .env first
./smoke.sh https://<SITE_ADDRESS> https://<your-app>.vercel.app
```

Grafana is bound to the VM's loopback. Reach it with `ssh -L 3000:127.0.0.1:3000 <user>@<vm>` and open
`http://localhost:3000` (user `admin`, password `GRAFANA_PASSWORD`, default `admin`: change it).

## 2. The UI on Vercel

In Vercel, import the repo and set **Root Directory** to `frontend` (`frontend/vercel.json` provides the build settings;
Node 22 is picked from `engines`). Environment variables, which are baked in at build time:

| Variable | Live demo | Standalone demo |
|---|---|---|
| `VITE_MOCK` | `false` | `true` (or unset) |
| `VITE_GATEWAY_URL` | `https://<SITE_ADDRESS>` | unused |

- **Live demo:** talks to the VM gateway. Put the resulting Vercel origin into `CORS_ALLOWED_ORIGINS` (full origin,
  `https://your-app.vercel.app`) and `WS_ALLOWED_ORIGINS` (host only, `your-app.vercel.app`) in the VM's `.env`, then
  `docker compose up -d`. CORS matches origins exactly, so a preview URL needs adding to the lists (comma-separated).
- **Standalone demo:** no VM at all. The UI runs its built-in simulator and shows the persistent "MOCK MODE: simulated data"
  banner. Use this if the VM is down or you only want a link that always works.

In live mode the UI shows what the gateway reports (backends `mock-a`/`mock-b`, model `mock`), and there is no banner,
because the data really comes from the gateway. The mock engines are visible in those names. Say "mock backends" when you
show it.

## What this exposes, and what it does not protect

- Only `/v1/*`, `/healthz` and `/readyz` are public. `/metrics`, Grafana, Prometheus and Kafka are not.
- Load is bounded, not authenticated: each mock backend takes `MOCK_MAX_CONCURRENT` (8) requests, at most `MAX_QUEUE` (32)
  more wait, the rest get `429`; requests time out at 30 s; bodies are capped at 64 KB. With a mock backend the cost of abuse is
  CPU, not money.
- **There is no authentication and no per-client rate limit** (a known gap in the README). That is acceptable for a mock
  demo. Do not point a public gateway like this at a paid or GPU-backed engine without adding both.
- CORS and the WebSocket origin check keep other *websites* from calling the gateway from a browser. They do not stop `curl`.
