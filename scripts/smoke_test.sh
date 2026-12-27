#!/usr/bin/env bash
set -euo pipefail

BASE_URL="${1:-http://localhost:8080}"
TMP_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_DIR"' EXIT

echo "1. Checking healthz..."
curl -fsS "$BASE_URL/healthz" | grep -q '"status":"ok"'

echo "2. Creating architectural sample PNG floorplans..."
python3 - "$TMP_DIR" <<'PY'
import sys, struct, zlib
from pathlib import Path

def make_arch_png(path: Path, w: int, h: int, accent: tuple[int, int, int]):
    def chunk(tag, data):
        return struct.pack("!I", len(data)) + tag + data + struct.pack("!I", zlib.crc32(tag + data) & 0xFFFFFFFF)
    grid = bytearray(b"\xfa\xfa\xfa" * (w * h))
    def fill_rect(x0, y0, x1, y1, rgb):
        r, g, b = rgb
        for y in range(max(0, y0), min(h, y1)):
            row = (y * w + max(0, x0)) * 3
            end = (y * w + min(w, x1)) * 3
            grid[row:end] = bytes((r, g, b)) * ((end - row) // 3)
    # Grid lines
    for x in range(0, w, 40):
        fill_rect(x, 0, x + 1, h, (232, 232, 236))
    for y in range(0, h, 40):
        fill_rect(0, y, w, y + 1, (232, 232, 236))
    # Outer structural walls & interior white slab
    fill_rect(40, 40, w - 40, h - 40, (24, 24, 27))
    fill_rect(45, 45, w - 45, h - 45, (255, 255, 255))
    # Main corridor
    fill_rect(80, h // 2 - 28, w - 80, h // 2 + 28, (244, 244, 248))
    # Rooms
    for rx0, ry0, rx1, ry1 in [(70, 70, 340, 250), (460, 70, 730, 250), (70, 350, 340, 530), (460, 350, 730, 530)]:
        fill_rect(rx0, ry0, rx1, ry1, (212, 212, 216))
        fill_rect(rx0 + 2, ry0 + 2, rx1 - 2, ry1 - 2, accent)
    # Central elevator core
    fill_rect(w // 2 - 42, h // 2 - 42, w // 2 + 42, h // 2 + 42, (79, 70, 229))
    fill_rect(w // 2 - 39, h // 2 - 39, w // 2 + 39, h // 2 + 39, (238, 242, 255))

    raw = b"".join(b"\x00" + bytes(grid[y * w * 3:(y + 1) * w * 3]) for y in range(h))
    ihdr = struct.pack("!IIBBBBB", w, h, 8, 2, 0, 0, 0)
    path.write_bytes(b"\x89PNG\r\n\x1a\n" + chunk(b"IHDR", ihdr) + chunk(b"IDAT", zlib.compress(raw)) + chunk(b"IEND", b""))

d = Path(sys.argv[1])
make_arch_png(d / "ground.png", 800, 600, (248, 250, 252))
make_arch_png(d / "floor1.png", 800, 600, (245, 248, 255))
PY

echo "3. Creating venue..."
VENUE_JSON=$(curl -fsS -X POST "$BASE_URL/api/venues" \
  -H "Content-Type: application/json" \
  -d '{"name":"Sample Tech Plaza","address":"100 Innovation Way","lat":12.9716,"lng":77.5946}')
VENUE_ID=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["id"])' "$VENUE_JSON")
VENUE_SLUG=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["slug"])' "$VENUE_JSON")

echo "4. Uploading multi-floor images..."
F0_JSON=$(curl -fsS -F "level_number=0" -F "label=Ground Floor" -F "file=@$TMP_DIR/ground.png" "$BASE_URL/api/venues/$VENUE_ID/floors")
F0_ID=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["floor"]["id"])' "$F0_JSON")
F1_JSON=$(curl -fsS -F "level_number=1" -F "label=Floor 1" -F "file=@$TMP_DIR/floor1.png" "$BASE_URL/api/venues/$VENUE_ID/floors")
F1_ID=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["floor"]["id"])' "$F1_JSON")

echo "5. Creating spots & elevator connector..."
curl -fsS -X POST "$BASE_URL/api/venues/$VENUE_ID/spots" \
  -H "Content-Type: application/json" \
  -d "{\"floor_id\":\"$F0_ID\",\"name\":\"Main Entrance\",\"category\":\"entrance\",\"x_norm\":0.15,\"y_norm\":0.85,\"is_entrance\":true,\"verified\":true}" >/dev/null

S1_JSON=$(curl -fsS -X POST "$BASE_URL/api/venues/$VENUE_ID/spots" \
  -H "Content-Type: application/json" \
  -d "{\"floor_id\":\"$F1_ID\",\"name\":\"Coffee Lounge\",\"category\":\"dining\",\"x_norm\":0.75,\"y_norm\":0.30,\"verified\":true}")
S1_ID=$(python3 -c 'import json,sys; print(json.loads(sys.argv[1])["id"])' "$S1_JSON")

curl -fsS -X POST "$BASE_URL/api/venues/$VENUE_ID/connectors" \
  -H "Content-Type: application/json" \
  -d "{\"shaft_code\":\"ELEVATOR_A\",\"connector_type\":\"elevator\",\"nodes\":[{\"floor_id\":\"$F0_ID\",\"x_norm\":0.5,\"y_norm\":0.5},{\"floor_id\":\"$F1_ID\",\"x_norm\":0.5,\"y_norm\":0.5}]}" >/dev/null

echo "6. Publishing & checking public map + cross-floor directions..."
curl -fsS -X POST "$BASE_URL/api/venues/$VENUE_ID/publish" | grep -q '"published":true'
curl -fsS "$BASE_URL/api/public/v/$VENUE_SLUG" | grep -q "Coffee Lounge"
curl -fsS "$BASE_URL/api/public/v/$VENUE_SLUG/directions?to_spot=$S1_ID&accessible=true" | grep -q "ELEVATOR_A"

echo "7. Downloading & verifying static .zip export..."
curl -fsS "$BASE_URL/api/venues/$VENUE_ID/export" -o "$TMP_DIR/export.zip"
python3 - "$TMP_DIR/export.zip" <<'PY'
import sys, zipfile
with zipfile.ZipFile(sys.argv[1]) as zf:
    names = set(zf.namelist())
    assert "index.html" in names, names
    assert "bundle.json" in names, names
    assert any(n.startswith("assets/floors/") for n in names), names
print("Verified zip entries:", sorted(names))
PY

echo "ALL SMOKE CHECKS PASSED! Public URL: $BASE_URL/v/$VENUE_SLUG?floor=1&spot=$S1_ID"
