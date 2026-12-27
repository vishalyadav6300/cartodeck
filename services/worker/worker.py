import json
import os
import shutil
import tempfile
import time
from pathlib import Path

import httpx

from extractor import analyze_floorplan_image, analyze_video
from media import extract_thumbnail, probe_media
from schematic import build_auto_floors_from_spots


API_BASE_URL = os.getenv("API_BASE_URL", "http://localhost:8080").rstrip("/")
AI_MODE = os.getenv("AI_MODE", "ollama").lower()
OLLAMA_URL = os.getenv("OLLAMA_URL", "http://ollama:11434")
OLLAMA_VISION_MODEL = os.getenv("OLLAMA_VISION_MODEL", "qwen2.5vl:3b")
WHISPER_MODEL = os.getenv("WHISPER_MODEL", "base")
GEMINI_API_KEY = os.getenv("GEMINI_API_KEY", "")
GEMINI_MODEL = os.getenv("GEMINI_MODEL", "gemini-2.5-flash")
POLL_INTERVAL_SEC = float(os.getenv("POLL_INTERVAL_SEC", "2"))


def process_claimed_job(client: httpx.Client, payload: dict) -> None:
    job = payload["job"]
    venue = payload["venue"]
    floors = payload.get("floors") or []
    job_id = job["id"]
    job_type = job["job_type"]
    input_url = f"{API_BASE_URL}{payload['input_url']}"

    work_dir = Path(tempfile.mkdtemp(prefix=f"cartodeck-{job_id}-"))
    try:
        ext = Path(job["input_key"]).suffix or (".mp4" if job_type == "VIDEO_SCAN" else ".png")
        input_path = work_dir / f"input{ext}"
        with client.stream("GET", input_url, timeout=120.0) as resp:
            resp.raise_for_status()
            with input_path.open("wb") as f:
                for chunk in resp.iter_bytes():
                    f.write(chunk)

        video_duration = 0
        detected_gps = ""
        if job_type == "IMAGE_SCAN":
            target_floor = next((f for f in floors if f["id"] == job.get("floor_id")), None)
            floor_label = target_floor["label"] if target_floor else "Floor"
            result, raw_json = analyze_floorplan_image(
                image_path=input_path,
                floor_label=floor_label,
                venue_name=venue["name"],
                ai_mode=AI_MODE,
                ollama_url=OLLAMA_URL,
                ollama_model=OLLAMA_VISION_MODEL,
                gemini_api_key=GEMINI_API_KEY,
                gemini_model=GEMINI_MODEL,
            )
        elif job_type == "VIDEO_SCAN":
            meta = probe_media(input_path)
            video_duration = meta["duration_sec"]
            if meta.get("gps"):
                detected_gps = json.dumps(meta["gps"])
            result, raw_json = analyze_video(
                video_path=input_path,
                work_dir=work_dir,
                duration_sec=video_duration,
                floors=floors,
                venue_name=venue["name"],
                ai_mode=AI_MODE,
                ollama_url=OLLAMA_URL,
                ollama_model=OLLAMA_VISION_MODEL,
                whisper_model=WHISPER_MODEL,
                gemini_api_key=GEMINI_API_KEY,
                gemini_model=GEMINI_MODEL,
            )
        else:
            raise ValueError(f"Unknown job_type: {job_type}")

        spots_payload = []
        for idx, sp in enumerate(result.spots):
            thumb_key = ""
            if job_type == "VIDEO_SCAN":
                midpoint = (sp.video_start_sec + sp.video_end_sec) // 2
                if video_duration > 0:
                    midpoint = min(midpoint, max(0, video_duration - 1))
                thumb_path = work_dir / f"thumb_{idx}.jpg"
                if extract_thumbnail(input_path, midpoint, thumb_path):
                    candidate_key = f"thumbnails/{job_id}/{idx}.jpg"
                    with thumb_path.open("rb") as tf:
                        up = client.post(
                            f"{API_BASE_URL}/api/internal/blobs",
                            data={"key": candidate_key},
                            files={"file": (f"{idx}.jpg", tf, "image/jpeg")},
                            timeout=30.0,
                        )
                        if up.status_code < 300:
                            thumb_key = candidate_key

            spot_dict = sp.model_dump()
            spot_dict["thumbnail_key"] = thumb_key
            if job.get("floor_id"):
                spot_dict["floor_id"] = job["floor_id"]
            spots_payload.append(spot_dict)

        auto_floors: list[dict] = []
        auto_connectors: list[dict] = []
        if job_type == "VIDEO_SCAN" and not job.get("floor_id"):
            auto_floors, auto_connectors, floor_uploads = build_auto_floors_from_spots(
                work_dir=work_dir,
                venue_id=venue["id"],
                venue_name=venue["name"],
                job_id=job_id,
                existing_floors=floors,
                spots_payload=spots_payload,
            )
            for blob_key, local_png in floor_uploads:
                with local_png.open("rb") as pf:
                    up = client.post(
                        f"{API_BASE_URL}/api/internal/blobs",
                        data={"key": blob_key},
                        files={"file": (local_png.name, pf, "image/png")},
                        timeout=30.0,
                    )
                    up.raise_for_status()

        comp = client.post(
            f"{API_BASE_URL}/api/internal/jobs/{job_id}/complete",
            json={
                "detected_gps": detected_gps,
                "raw_ai_json": raw_json,
                "spots": spots_payload,
                "auto_floors": auto_floors,
                "auto_connectors": auto_connectors,
            },
            timeout=30.0,
        )
        comp.raise_for_status()
        print(f"[worker] completed job {job_id} ({job_type}, spots={len(spots_payload)}, auto_floors={len(auto_floors)})")
    except Exception as exc:
        print(f"[worker] failed job {job_id}: {exc}")
        try:
            client.post(
                f"{API_BASE_URL}/api/internal/jobs/{job_id}/fail",
                json={"error_msg": str(exc)},
                timeout=10.0,
            )
        except Exception:
            pass
    finally:
        shutil.rmtree(work_dir, ignore_errors=True)


def run_forever() -> None:
    print(f"[worker] started (api={API_BASE_URL}, ai_mode={AI_MODE}, model={OLLAMA_VISION_MODEL})")
    with httpx.Client() as client:
        while True:
            try:
                res = client.post(f"{API_BASE_URL}/api/internal/jobs/claim", timeout=15.0)
                if res.status_code == 200:
                    process_claimed_job(client, res.json())
                    continue
            except Exception as exc:
                print(f"[worker] poll error: {exc}")
            time.sleep(POLL_INTERVAL_SEC)


if __name__ == "__main__":
    run_forever()
