# CartoDeck

**Open-source, laptop-first multi-floor map & wayfinding generator.**

Upload floorplan image(s) (and optionally a walkthrough video) on your laptop, auto-detect or pin spots across multiple floors, generate shareable indoor/outdoor map links, and export a **standalone static map app (`.zip`)** you can host anywhere for free.

Licensed under the **Apache License 2.0**.

---

## Quickstart (Laptop — Zero Cloud Keys Required)

**Requirements:** Docker Desktop (or Docker Engine + Compose).

```bash
git clone https://github.com/your-org/cartodeck.git
cd cartodeck
docker compose up --build
```

Open **http://localhost:8080** in your browser:
1. Click **Create New Map**, enter a place name (and optional street address for outdoor OpenStreetMap/Google/Apple Maps links).
2. Upload one or more **floorplan images** (`B1`, `G`, `1`, `2`, ...).
3. Drop pins directly on each floor (or enable AI auto-detection below), link **Elevators / Stairs** across floors, and click **Publish**.
4. Share `/v/<slug>?floor=1&spot=<id>` or click **Download Static App (.zip)** for a self-contained offline/static HTML bundle.

---

## Running with Bundled Local AI (`Ollama` + `Whisper` + `FFmpeg`)

To automatically extract rooms/shops from floorplan images **and** analyze walkthrough videos locally (free & offline):

```bash
docker compose --profile ai up --build
```

This starts:
- **`app`**: Go backend + embedded React/Leaflet UI (`:8080`)
- **`ollama`**: Local Vision-Language Model server (`qwen2.5vl:3b` by default, configurable via `OLLAMA_VISION_MODEL`)
- **`worker`**: Python worker with `FFmpeg`, `faster-whisper` (audio transcription), and vision extraction

### Optional Modes (`AI_MODE`)
- `AI_MODE=ollama` *(default in `--profile ai`)*: 100% local open-source VLM + Whisper.
- `AI_MODE=gemini`: Set `GEMINI_API_KEY` in `.env` for cloud multimodal video extraction.
- `AI_MODE=mock`: Deterministic sample extraction for testing/CI without GPUs or API keys.

---

## Architecture & Scale-Out Path

- **Laptop Mode (Default):** Single Go binary/container with embedded React UI (`go:embed`), **SQLite** (`modernc.org/sqlite`), and local disk storage (`./data`).
- **Scale Mode (`--profile scale`):** PostgreSQL + Valkey + MinIO/S3, ready for **Kubernetes / Helm / Terraform / Argo CD / Prometheus (`/metrics`) / Grafana**.

See [`deploy/`](deploy/) for starter Prometheus config and Kubernetes/Helm templates.
