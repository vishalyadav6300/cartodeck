import math
import re
from pathlib import Path
from PIL import Image, ImageDraw, ImageFont


def _load_font(size: int, bold: bool = False) -> ImageFont.ImageFont:
    candidates = (
        ["/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf", "/System/Library/Fonts/Helvetica.ttc"]
        if bold
        else ["/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf", "/System/Library/Fonts/Helvetica.ttc"]
    )
    for fp in candidates:
        if Path(fp).exists():
            try:
                return ImageFont.truetype(fp, size=size)
            except Exception:
                pass
    return ImageFont.load_default()


def parse_level_number(label: str, fallback_idx: int) -> int:
    """Infer an integer floor level from a human label like 'Ground', 'B1', or 'Floor 2'."""
    low = (label or "").strip().lower()
    if not low or "ground" in low or "lobby" in low or low == "g":
        return 0
    m_base = re.search(r"(?:basement|b)\s*[-#]?\s*(\d+)", low)
    if m_base:
        return -int(m_base.group(1))
    m_num = re.search(r"(-?\d+)", low)
    if m_num:
        return int(m_num.group(1))
    return fallback_idx


def compute_snake_positions(count: int) -> list[tuple[float, float]]:
    """Lay out N spots along a clean winding path within normalized [0..1] coordinates."""
    if count <= 0:
        return []
    if count == 1:
        return [(0.48, 0.52)]

    cols = min(4, max(2, math.ceil(math.sqrt(count * 1.5))))
    rows = math.ceil(count / cols)
    x_min, x_max = 0.18, 0.76
    y_min, y_max = 0.28, 0.76

    positions: list[tuple[float, float]] = []
    for idx in range(count):
        r = idx // cols
        c = idx % cols
        if r % 2 == 1:
            c = cols - 1 - c
        x = x_min + (x_max - x_min) * (c / max(1, cols - 1))
        y = 0.52 if rows == 1 else y_min + (y_max - y_min) * (r / max(1, rows - 1))
        positions.append((round(x, 4), round(y, 4)))
    return positions


def render_schematic_floorplan(
    out_path: Path,
    venue_name: str,
    floor_label: str,
    spots: list[dict],
    connector_point: tuple[float, float] | None = None,
    connector_label: str = "ELEVATOR A",
    width: int = 1200,
    height: int = 800,
) -> tuple[int, int]:
    """Render a clean architectural-style 2D schematic floorplan PNG."""
    out_path.parent.mkdir(parents=True, exist_ok=True)
    img = Image.new("RGB", (width, height), (250, 250, 250))
    draw = ImageDraw.Draw(img)

    title_font = _load_font(18, bold=True)
    room_font = _load_font(14, bold=True)
    meta_font = _load_font(11, bold=False)

    # Architectural drafting grid
    for gx in range(0, width, 40):
        col = (228, 228, 231) if gx % 160 == 0 else (240, 240, 244)
        draw.line([(gx, 0), (gx, height)], fill=col, width=1)
    for gy in range(0, height, 40):
        col = (228, 228, 231) if gy % 160 == 0 else (240, 240, 244)
        draw.line([(0, gy), (width, gy)], fill=col, width=1)

    # Outer structural shell (double architectural wall)
    pad = 54
    draw.rounded_rectangle(
        [(pad, 92), (width - pad, height - pad)],
        radius=16,
        fill=(255, 255, 255),
        outline=(24, 24, 27),
        width=4,
    )
    draw.rounded_rectangle(
        [(pad + 8, 100), (width - pad - 8, height - pad - 8)],
        radius=10,
        fill=(255, 255, 255),
        outline=(212, 212, 216),
        width=1,
    )

    # Minimal architectural title block
    draw.text((pad, 34), f"{venue_name.upper()}  —  {floor_label.upper()}", fill=(24, 24, 27), font=title_font)
    draw.text((pad, 60), "AUTO-GENERATED WALKTHROUGH SCHEMATIC", fill=(113, 113, 122), font=meta_font)

    # Subtle interior corridor spine connecting spots
    coords = [
        (int(sp["x_norm"] * width), int(sp["y_norm"] * height))
        for sp in spots
        if sp.get("x_norm") is not None and sp.get("y_norm") is not None
    ]
    for i in range(len(coords) - 1):
        x1, y1 = coords[i]
        x2, y2 = coords[i + 1]
        draw.line([(x1, y1), (x2, y2)], fill=(224, 231, 255), width=26)
        draw.line([(x1, y1), (x2, y2)], fill=(129, 140, 248), width=2)

    # Clean architectural zone rooms
    box_w, box_h = 200, 106
    for idx, sp in enumerate(spots):
        if sp.get("x_norm") is None or sp.get("y_norm") is None:
            continue
        cx = int(sp["x_norm"] * width)
        cy = int(sp["y_norm"] * height)
        is_ent = bool(sp.get("is_entrance"))
        fill_col = (240, 253, 250) if is_ent else (250, 250, 252)
        border_col = (15, 118, 110) if is_ent else (63, 63, 70)
        draw.rounded_rectangle(
            [(cx - box_w // 2, cy - box_h // 2), (cx + box_w // 2, cy + box_h // 2)],
            radius=10,
            fill=fill_col,
            outline=border_col,
            width=2,
        )
        title = f"{idx + 1:02d}  {sp['name'][:20]}"
        cat = sp.get("category", "general").upper()
        draw.text((cx - box_w // 2 + 14, cy - 22), title, fill=(24, 24, 27), font=room_font)
        draw.text((cx - box_w // 2 + 14, cy + 8), cat, fill=(113, 113, 122), font=meta_font)

    if connector_point is not None:
        kx = int(connector_point[0] * width)
        ky = int(connector_point[1] * height)
        draw.rounded_rectangle(
            [(kx - 76, ky - 36), (kx + 76, ky + 36)],
            radius=10,
            fill=(238, 242, 255),
            outline=(79, 70, 229),
            width=2,
        )
        draw.text((kx - 58, ky - 8), connector_label[:16].upper(), fill=(55, 48, 163), font=meta_font)

    img.save(out_path, format="PNG")
    return width, height


def build_auto_floors_from_spots(
    work_dir: Path,
    venue_id: str,
    venue_name: str,
    job_id: str,
    existing_floors: list[dict],
    spots_payload: list[dict],
) -> tuple[list[dict], list[dict], list[tuple[str, Path]]]:
    """
    Create schematic 2D floorplans for any floors detected in a video that don't yet exist
    on the venue, assigning clean non-overlapping (x_norm, y_norm) coordinates to their spots.
    Returns (auto_floors, auto_connectors, files_to_upload[(blob_key, local_path)]).
    """
    existing_by_label = {f["label"].strip().lower(): f for f in existing_floors}
    used_levels = {int(f["level_number"]) for f in existing_floors}

    grouped: dict[str, list[dict]] = {}
    for sp in spots_payload:
        if sp.get("floor_id"):
            continue
        hint = (sp.get("floor_hint") or "").strip() or "Ground Floor"
        matched = existing_by_label.get(hint.lower())
        if matched:
            sp["floor_id"] = matched["id"]
            continue
        grouped.setdefault(hint, []).append(sp)

    if not grouped:
        return [], [], []

    total_floors_after = len(existing_floors) + len(grouped)
    connector_pt = (0.86, 0.50) if total_floors_after > 1 else None

    auto_floors: list[dict] = []
    uploads: list[tuple[str, Path]] = []
    for idx, (label, floor_spots) in enumerate(grouped.items()):
        level = parse_level_number(label, idx)
        while level in used_levels:
            level += 1
        used_levels.add(level)

        positions = compute_snake_positions(len(floor_spots))
        for sp, (xn, yn) in zip(floor_spots, positions):
            sp["x_norm"] = xn
            sp["y_norm"] = yn

        temp_key = f"auto_{level}"
        for sp in floor_spots:
            sp["floor_temp_key"] = temp_key

        local_png = work_dir / f"schematic_{level}.png"
        w, h = render_schematic_floorplan(
            out_path=local_png,
            venue_name=venue_name,
            floor_label=label,
            spots=floor_spots,
            connector_point=connector_pt,
            connector_label="ELEVATOR A",
        )
        blob_key = f"floors/{venue_id}/{job_id}_{level}.png"
        uploads.append((blob_key, local_png))
        auto_floors.append(
            {
                "temp_key": temp_key,
                "level_number": level,
                "label": label,
                "image_key": blob_key,
                "width_px": w,
                "height_px": h,
            }
        )

    auto_connectors: list[dict] = []
    if len(auto_floors) >= 2:
        auto_connectors.append(
            {
                "shaft_code": "ELEVATOR_A",
                "connector_type": "elevator",
                "nodes": [
                    {"floor_temp_key": af["temp_key"], "x_norm": 0.86, "y_norm": 0.50}
                    for af in auto_floors
                ],
            }
        )

    return auto_floors, auto_connectors, uploads
