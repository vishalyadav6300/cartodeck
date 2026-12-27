from pathlib import Path

from extractor import analyze_floorplan_image, analyze_video, parse_ai_json
from media import parse_gps_tags
from schematic import build_auto_floors_from_spots


def test_parse_ai_json_with_fences():
    raw = """```json
    {"spots": [{"name": "Cafe", "category": "dining", "floor_hint": "Ground", "x_norm": 0.4, "y_norm": 0.6}]}
    ```"""
    parsed = parse_ai_json(raw)
    assert len(parsed.spots) == 1
    assert parsed.spots[0].name == "Cafe"
    assert parsed.spots[0].x_norm == 0.4


def test_parse_gps_tags_iso6709():
    gps = parse_gps_tags({"com.apple.quicktime.location.ISO6709": "+37.7749-122.4194+010.000/"})
    assert gps == {"lat": 37.7749, "lng": -122.4194}


def test_mock_image_and_video_scan(tmp_path: Path):
    dummy_img = tmp_path / "floor.png"
    dummy_img.write_bytes(b"png")
    img_res, _ = analyze_floorplan_image(
        image_path=dummy_img,
        floor_label="Ground Floor",
        venue_name="Demo Mall",
        ai_mode="mock",
        ollama_url="",
        ollama_model="",
        gemini_api_key="",
        gemini_model="",
    )
    assert len(img_res.spots) == 3
    assert any(s.is_entrance for s in img_res.spots)

    dummy_vid = tmp_path / "tour.mp4"
    dummy_vid.write_bytes(b"mp4")
    vid_res, _ = analyze_video(
        video_path=dummy_vid,
        work_dir=tmp_path,
        duration_sec=24,
        floors=[{"level_number": 0, "label": "Ground"}, {"level_number": 1, "label": "Floor 1"}],
        venue_name="Demo Mall",
        ai_mode="mock",
        ollama_url="",
        ollama_model="",
        whisper_model="base",
        gemini_api_key="",
        gemini_model="",
    )
    assert len(vid_res.spots) == 3
    assert vid_res.spots[-1].floor_hint == "Floor 1"


def test_build_auto_floors_from_spots_video_only(tmp_path: Path):
    spots = [
        {"name": "Entrance", "category": "entrance", "floor_hint": "Ground Floor", "is_entrance": True},
        {"name": "Cafe", "category": "dining", "floor_hint": "Ground Floor", "is_entrance": False},
        {"name": "Lab 1", "category": "landmark", "floor_hint": "Floor 1", "is_entrance": False},
    ]
    auto_floors, auto_connectors, uploads = build_auto_floors_from_spots(
        work_dir=tmp_path,
        venue_id="v1",
        venue_name="Video Only Building",
        job_id="j1",
        existing_floors=[],
        spots_payload=spots,
    )
    assert len(auto_floors) == 2
    assert auto_floors[0]["level_number"] == 0
    assert auto_floors[1]["level_number"] == 1
    assert len(auto_connectors) == 1
    assert auto_connectors[0]["connector_type"] == "elevator"
    assert len(uploads) == 2
    for _, png_path in uploads:
        assert png_path.exists() and png_path.stat().st_size > 100
    assert all(sp.get("floor_temp_key") and sp.get("x_norm") is not None for sp in spots)
