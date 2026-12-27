import base64
import json
import os
import re
from pathlib import Path
from typing import Optional

import httpx
from pydantic import BaseModel, Field

from media import extract_audio, extract_keyframes, downsample_video


class ExtractedSpot(BaseModel):
    name: str
    category: str = "general"
    floor_hint: str = ""
    details: str = ""
    spatial_clues: str = ""
    visible_signage: str = ""
    x_norm: Optional[float] = Field(default=None, ge=0.0, le=1.0)
    y_norm: Optional[float] = Field(default=None, ge=0.0, le=1.0)
    video_start_sec: int = 0
    video_end_sec: int = 0
    is_entrance: bool = False


class ExtractionResult(BaseModel):
    spots: list[ExtractedSpot] = Field(default_factory=list)


def parse_ai_json(raw_text: str) -> ExtractionResult:
    """Parse JSON from an LLM response, stripping optional markdown fences."""
    cleaned = raw_text.strip()
    fence = re.search(r"```(?:json)?\s*([\s\S]*?)```", cleaned)
    if fence:
        cleaned = fence.group(1).strip()
    data = json.loads(cleaned)
    if isinstance(data, list):
        data = {"spots": data}
    return ExtractionResult.model_validate(data)


def transcribe_audio_local(wav_path: Path, model_size: str = "base") -> str:
    """Transcribe walkthrough narration locally with faster-whisper."""
    try:
        from faster_whisper import WhisperModel
    except ImportError:
        return ""

    model = WhisperModel(model_size, device="cpu", compute_type="int8")
    segments, _ = model.transcribe(str(wav_path))
    lines = [f"[{int(seg.start)}s-{int(seg.end)}s] {seg.text.strip()}" for seg in segments if seg.text.strip()]
    return "\n".join(lines)


def _encode_b64(path: Path) -> str:
    return base64.b64encode(path.read_bytes()).decode("ascii")


def analyze_floorplan_image(
    image_path: Path,
    floor_label: str,
    venue_name: str,
    ai_mode: str,
    ollama_url: str,
    ollama_model: str,
    gemini_api_key: str,
    gemini_model: str,
) -> tuple[ExtractionResult, str]:
    """Detect rooms, shops, entrances, and connectors from a floorplan image."""
    if ai_mode == "mock":
        res = ExtractionResult(
            spots=[
                ExtractedSpot(
                    name=f"{floor_label} Main Entrance",
                    category="entrance",
                    floor_hint=floor_label,
                    details="Primary entry point detected on floorplan",
                    x_norm=0.15,
                    y_norm=0.82,
                    is_entrance=True,
                ),
                ExtractedSpot(
                    name=f"{floor_label} Reception & Info Desk",
                    category="service",
                    floor_hint=floor_label,
                    details="Central visitor desk near main corridor",
                    x_norm=0.45,
                    y_norm=0.52,
                ),
                ExtractedSpot(
                    name=f"{floor_label} Restrooms",
                    category="restroom",
                    floor_hint=floor_label,
                    details="Accessible restrooms on east wing",
                    x_norm=0.78,
                    y_norm=0.35,
                ),
            ]
        )
        return res, res.model_dump_json()

    prompt = (
        f"You are analyzing a floorplan image for '{venue_name}', level '{floor_label}'. "
        "Identify all visible rooms, shops, entrances, restrooms, elevators, stairs, and landmarks. "
        "Return strict JSON matching {\"spots\": [{\"name\": str, \"category\": str, \"floor_hint\": str, "
        "\"details\": str, \"visible_signage\": str, \"x_norm\": float (0..1 left-to-right), "
        "\"y_norm\": float (0..1 top-to-bottom), \"is_entrance\": bool}]}."
    )

    if ai_mode == "ollama":
        payload = {
            "model": ollama_model,
            "stream": False,
            "format": "json",
            "messages": [
                {"role": "user", "content": prompt, "images": [_encode_b64(image_path)]}
            ],
        }
        with httpx.Client(timeout=180.0) as client:
            r = client.post(f"{ollama_url.rstrip('/')}/api/chat", json=payload)
            r.raise_for_status()
            content = r.json()["message"]["content"]
        return parse_ai_json(content), content

    if ai_mode == "gemini":
        from google import genai
        from google.genai import types

        client = genai.Client(api_key=gemini_api_key)
        img_bytes = image_path.read_bytes()
        resp = client.models.generate_content(
            model=gemini_model,
            contents=[
                types.Part.from_bytes(data=img_bytes, mime_type="image/png"),
                prompt,
            ],
            config=types.GenerateContentConfig(response_mime_type="application/json"),
        )
        return parse_ai_json(resp.text), resp.text

    raise ValueError(f"Unsupported AI_MODE: {ai_mode}")


def analyze_video(
    video_path: Path,
    work_dir: Path,
    duration_sec: int,
    floors: list[dict],
    venue_name: str,
    ai_mode: str,
    ollama_url: str,
    ollama_model: str,
    whisper_model: str,
    gemini_api_key: str,
    gemini_model: str,
) -> tuple[ExtractionResult, str]:
    """Extract places, details, floor hints, and timestamps from a walkthrough video."""
    floor_labels = (
        [f.get("label", f"Floor {f.get('level_number', 0)}") for f in floors]
        if floors
        else ["Ground Floor", "Floor 1"]
    )

    if ai_mode == "mock":
        dur = max(duration_sec, 1)
        seg = max(1, dur // max(2, len(floor_labels) + 1))
        spots = [
            ExtractedSpot(
                name="Main Entrance Lobby",
                category="entrance",
                floor_hint=floor_labels[0],
                details="Entry doors, security check, and directory board",
                spatial_clues="Walk straight inside from street entrance",
                visible_signage="Welcome Lobby",
                x_norm=0.2,
                y_norm=0.8,
                video_start_sec=0,
                video_end_sec=min(dur, seg),
                is_entrance=True,
            ),
            ExtractedSpot(
                name="Central Cafe & Seating",
                category="dining",
                floor_hint=floor_labels[0],
                details="Coffee counter and lounge tables near the atrium",
                spatial_clues="Turn left past the directory board",
                visible_signage="Atrium Cafe",
                x_norm=0.55,
                y_norm=0.45,
                video_start_sec=min(max(0, dur - 1), seg),
                video_end_sec=min(dur, seg * 2),
            ),
        ]
        if len(floor_labels) > 1:
            spots.append(
                ExtractedSpot(
                    name=f"{floor_labels[1]} Gallery & Exhibits",
                    category="landmark",
                    floor_hint=floor_labels[1],
                    details="Main upper-level hall reached via central elevator",
                    spatial_clues="Exit elevator and turn right",
                    visible_signage=floor_labels[1],
                    x_norm=0.65,
                    y_norm=0.35,
                    video_start_sec=min(max(0, dur - 1), seg * 2),
                    video_end_sec=dur,
                )
            )
        res = ExtractionResult(spots=spots)
        return res, res.model_dump_json()

    floor_context = ", ".join(floor_labels) if floors else "No pre-uploaded floors; infer floor labels like Ground Floor, Floor 1, Basement 1"
    prompt = (
        f"You are analyzing a walkthrough video of '{venue_name}'. Floor context: [{floor_context}]. "
        "Extract every distinct place, room, shop, entrance, elevator/stairs, or landmark visited in order with timestamps. "
        "Return strict JSON matching {\"spots\": [{\"name\": str, \"category\": str, \"floor_hint\": str, "
        "\"details\": str, \"spatial_clues\": str, \"visible_signage\": str, "
        "\"video_start_sec\": int, \"video_end_sec\": int, \"is_entrance\": bool}]}."
    )

    if ai_mode == "ollama":
        wav_path = work_dir / "audio.wav"
        transcript = ""
        if extract_audio(video_path, wav_path):
            transcript = transcribe_audio_local(wav_path, model_size=whisper_model)

        frames = extract_keyframes(video_path, work_dir / "frames", duration_sec=duration_sec, max_frames=10)
        frame_notes = ", ".join(f"{ts}s" for ts, _ in frames)
        full_prompt = (
            f"{prompt}\nSampled frame timestamps (in order): [{frame_notes}].\n"
            + (f"Audio transcript:\n{transcript}\n" if transcript else "No spoken audio track.")
        )
        images_b64 = [_encode_b64(fp) for _, fp in frames]
        payload = {
            "model": ollama_model,
            "stream": False,
            "format": "json",
            "messages": [{"role": "user", "content": full_prompt, "images": images_b64}],
        }
        with httpx.Client(timeout=300.0) as client:
            r = client.post(f"{ollama_url.rstrip('/')}/api/chat", json=payload)
            r.raise_for_status()
            content = r.json()["message"]["content"]
        return parse_ai_json(content), content

    if ai_mode == "gemini":
        from google import genai
        from google.genai import types

        client = genai.Client(api_key=gemini_api_key)
        compact = downsample_video(video_path, work_dir / "analysis.mp4")
        uploaded = client.files.upload(file=str(compact))
        resp = client.models.generate_content(
            model=gemini_model,
            contents=[uploaded, prompt],
            config=types.GenerateContentConfig(response_mime_type="application/json"),
        )
        return parse_ai_json(resp.text), resp.text

    raise ValueError(f"Unsupported AI_MODE: {ai_mode}")
