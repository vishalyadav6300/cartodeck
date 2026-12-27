import json
import re
import subprocess
from pathlib import Path
from typing import Optional


def probe_media(path: Path) -> dict:
    """Inspect media duration, audio presence, and embedded GPS tags via ffprobe."""
    cmd = [
        "ffprobe",
        "-v",
        "quiet",
        "-print_format",
        "json",
        "-show_format",
        "-show_streams",
        str(path),
    ]
    res = subprocess.run(cmd, capture_output=True, text=True, check=False)
    if res.returncode != 0 or not res.stdout.strip():
        return {"duration_sec": 0, "has_audio": False, "gps": None}

    data = json.loads(res.stdout)
    fmt = data.get("format", {})
    streams = data.get("streams", [])
    duration = int(float(fmt.get("duration", 0) or 0))
    has_audio = any(s.get("codec_type") == "audio" for s in streams)
    gps = parse_gps_tags(fmt.get("tags", {}))
    return {"duration_sec": duration, "has_audio": has_audio, "gps": gps}


def parse_gps_tags(tags: dict) -> Optional[dict]:
    """Extract ISO-6709 GPS coordinates (e.g. +12.9716+077.5946/) from video tags."""
    if not tags:
        return None
    for key in ("location", "location-eng", "com.apple.quicktime.location.ISO6709"):
        val = tags.get(key)
        if not val:
            continue
        m = re.match(r"([+-]\d+(?:\.\d+)?)([+-]\d+(?:\.\d+)?)", str(val).strip())
        if m:
            return {"lat": float(m.group(1)), "lng": float(m.group(2))}
    return None


def extract_audio(video_path: Path, wav_path: Path) -> bool:
    """Extract a 16kHz mono WAV track for Whisper transcription."""
    cmd = [
        "ffmpeg",
        "-y",
        "-i",
        str(video_path),
        "-vn",
        "-acodec",
        "pcm_s16le",
        "-ar",
        "16000",
        "-ac",
        "1",
        str(wav_path),
    ]
    res = subprocess.run(cmd, capture_output=True, check=False)
    return res.returncode == 0 and wav_path.exists() and wav_path.stat().st_size > 1000


def extract_keyframes(video_path: Path, out_dir: Path, duration_sec: int, max_frames: int = 12) -> list[tuple[int, Path]]:
    """Sample evenly spaced JPEG frames across the video for local VLM analysis."""
    out_dir.mkdir(parents=True, exist_ok=True)
    dur = max(duration_sec, 1)
    step = max(1, dur // max_frames)
    pattern = str(out_dir / "frame_%04d.jpg")
    cmd = [
        "ffmpeg",
        "-y",
        "-i",
        str(video_path),
        "-vf",
        f"fps=1/{step},scale='min(960,iw)':-2",
        "-q:v",
        "4",
        pattern,
    ]
    subprocess.run(cmd, capture_output=True, check=False)
    frames = sorted(out_dir.glob("frame_*.jpg"))[:max_frames]
    return [(idx * step, fp) for idx, fp in enumerate(frames)]


def extract_thumbnail(video_path: Path, timestamp_sec: int, out_path: Path) -> bool:
    """Capture a single JPEG thumbnail at timestamp_sec."""
    out_path.parent.mkdir(parents=True, exist_ok=True)
    cmd = [
        "ffmpeg",
        "-y",
        "-ss",
        str(max(0, timestamp_sec)),
        "-i",
        str(video_path),
        "-frames:v",
        "1",
        "-vf",
        "scale='min(640,iw)':-2",
        "-q:v",
        "3",
        str(out_path),
    ]
    res = subprocess.run(cmd, capture_output=True, check=False)
    return res.returncode == 0 and out_path.exists()


def downsample_video(video_path: Path, out_path: Path) -> Path:
    """Create a compact 1fps <=720p MP4 for cloud multimodal upload."""
    cmd = [
        "ffmpeg",
        "-y",
        "-i",
        str(video_path),
        "-vf",
        "fps=1,scale='min(1280,iw)':-2",
        "-c:v",
        "libx264",
        "-preset",
        "veryfast",
        "-crf",
        "28",
        "-c:a",
        "aac",
        "-b:a",
        "64k",
        str(out_path),
    ]
    res = subprocess.run(cmd, capture_output=True, check=False)
    if res.returncode == 0 and out_path.exists():
        return out_path
    return video_path
