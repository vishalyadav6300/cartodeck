package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"path"
	"strings"

	"github.com/cartodeck/cartodeck/services/api/internal/blob"
	"github.com/cartodeck/cartodeck/services/api/internal/models"
)

// BuildStaticZip generates a self-contained static HTML/JS/JSON + media bundle (.zip)
// that opens directly in a browser (even via file://) or deploys to any static host.
func BuildStaticZip(bundle models.VenueBundle, blobs blob.Store) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	copied := map[string]string{}
	addBlob := func(key string) string {
		if key == "" {
			return ""
		}
		if rel, ok := copied[key]; ok {
			return rel
		}
		rc, _, err := blobs.Get(key)
		if err != nil {
			return ""
		}
		defer rc.Close()

		relPath := "assets/" + strings.TrimLeft(path.Clean(key), "/")
		w, err := zw.Create(relPath)
		if err != nil {
			return ""
		}
		if _, err := io.Copy(w, rc); err != nil {
			return ""
		}
		copied[key] = relPath
		return relPath
	}

	// Rewrite URLs in exported bundle to relative asset paths.
	exported := bundle
	exported.Jobs = nil

	exported.Floors = make([]models.Floor, len(bundle.Floors))
	for i, f := range bundle.Floors {
		f.ImageURL = addBlob(f.ImageKey)
		exported.Floors[i] = f
	}

	exported.Spots = make([]models.Spot, 0, len(bundle.Spots))
	for _, s := range bundle.Spots {
		if !s.Verified && s.XNorm == nil {
			continue
		}
		s.ThumbnailURL = addBlob(s.ThumbnailKey)
		s.VideoURL = addBlob(s.VideoKey)
		exported.Spots = append(exported.Spots, s)
	}

	jsonBytes, err := json.MarshalIndent(exported, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal bundle: %w", err)
	}

	jw, err := zw.Create("bundle.json")
	if err != nil {
		return nil, err
	}
	if _, err := jw.Write(jsonBytes); err != nil {
		return nil, err
	}

	// Safe escape for inline </script> injection prevention.
	safeJSON := strings.ReplaceAll(string(jsonBytes), "</", "<\\/")
	htmlBuf, err := renderHTML(exported.Venue.Name, safeJSON)
	if err != nil {
		return nil, fmt.Errorf("render index.html: %w", err)
	}

	hw, err := zw.Create("index.html")
	if err != nil {
		return nil, err
	}
	if _, err := hw.Write(htmlBuf); err != nil {
		return nil, err
	}

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func renderHTML(title, safeBundleJSON string) ([]byte, error) {
	tmpl, err := template.New("index").Parse(staticViewerHTML)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	err = tmpl.Execute(&out, struct {
		Title      string
		BundleJSON template.JS
	}{
		Title:      title,
		BundleJSON: template.JS(safeBundleJSON),
	})
	return out.Bytes(), err
}

const staticViewerHTML = `<!doctype html>
<html lang="en">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>{{.Title}} — CartoDeck</title>
  <link rel="stylesheet" href="https://unpkg.com/leaflet@1.9.4/dist/leaflet.css" />
  <style>
    * { box-sizing: border-box; }
    body { margin: 0; font-family: "Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif; color: #18181b; background: #fafafa; height: 100vh; display: flex; flex-direction: column; }
    header { background: #ffffff; border-bottom: 1px solid #e4e4e7; padding: 12px 20px; display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: 10px; }
    header h1 { margin: 0; font-size: 15px; font-weight: 700; color: #09090b; }
    header .sub { font-size: 12px; color: #71717a; margin-top: 2px; }
    .links a { color: #3f3f46; text-decoration: none; font-size: 12px; font-weight: 500; margin-left: 8px; border: 1px solid #e4e4e7; padding: 5px 10px; border-radius: 8px; background: #fff; }
    .links a:hover { background: #f4f4f5; }
    main { flex: 1; display: grid; grid-template-columns: 350px 1fr; min-height: 0; }
    aside { background: #fff; border-right: 1px solid #e4e4e7; display: flex; flex-direction: column; overflow: hidden; }
    .search-box { padding: 14px; border-bottom: 1px solid #e4e4e7; }
    .search-box input { width: 100%; padding: 9px 12px; border: 1px solid #d4d4d8; border-radius: 10px; font-size: 13px; background: #fafafa; }
    .spot-list { flex: 1; overflow-y: auto; padding: 12px; }
    .spot-item { padding: 12px; border: 1px solid #e4e4e7; border-radius: 12px; margin-bottom: 8px; cursor: pointer; background: #fff; transition: all 120ms ease; }
    .spot-item:hover { border-color: #a5b4fc; background: #eef2ff40; }
    .spot-item h4 { margin: 0 0 6px 0; font-size: 13px; font-weight: 600; color: #09090b; }
    .badge { display: inline-block; font-size: 11px; padding: 2px 8px; border-radius: 6px; background: #f4f4f5; color: #3f3f46; margin-right: 6px; font-weight: 500; }
    .map-wrap { position: relative; height: 100%; }
    #map { width: 100%; height: 100%; background-color: #f4f4f5; background-image: radial-gradient(#d4d4d8 1px, transparent 1px); background-size: 20px 20px; }
    .floors { position: absolute; right: 16px; top: 16px; z-index: 1000; display: flex; flex-direction: column; gap: 4px; background: rgba(255,255,255,0.96); padding: 6px; border-radius: 12px; border: 1px solid #e4e4e7; box-shadow: 0 6px 16px rgba(0,0,0,0.08); }
    .floors button { border: none; background: transparent; padding: 6px 12px; border-radius: 8px; cursor: pointer; font-size: 12px; font-weight: 600; color: #52525b; }
    .floors button.active { background: #18181b; color: #fff; }
    .detail { padding: 16px; overflow-y: auto; flex: 1; display: none; }
    .detail.open { display: block; }
    .detail img, .detail video { width: 100%; border-radius: 10px; margin-top: 10px; max-height: 190px; object-fit: cover; border: 1px solid #e4e4e7; }
    .back-btn { border: 1px solid #e4e4e7; background: #fff; padding: 6px 10px; border-radius: 8px; font-size: 12px; font-weight: 600; cursor: pointer; margin-bottom: 12px; }
    @media (max-width: 768px) { main { grid-template-columns: 1fr; grid-template-rows: 1fr 260px; } aside { order: 2; } }
  </style>
</head>
<body>
  <header>
    <div>
      <h1 id="venue-name"></h1>
      <div class="sub" id="venue-addr"></div>
    </div>
    <div class="links" id="outdoor-links"></div>
  </header>
  <main>
    <aside>
      <div id="browse-pane" style="display:flex;flex-direction:column;flex:1;min-height:0;">
        <div class="search-box"><input id="search" type="text" placeholder="Search places across all floors..." /></div>
        <div class="spot-list" id="spot-list"></div>
      </div>
      <div class="detail" id="detail"></div>
    </aside>
    <div class="map-wrap">
      <div id="map"></div>
      <div class="floors" id="floors"></div>
    </div>
  </main>
  <script src="https://unpkg.com/leaflet@1.9.4/dist/leaflet.js"></script>
  <script>
    const bundle = {{.BundleJSON}};
    const floors = [...(bundle.floors || [])].sort((a, b) => b.level_number - a.level_number);
    const floorById = Object.fromEntries(floors.map(f => [f.id, f]));
    const spots = bundle.spots || [];
    const params = new URLSearchParams(location.search);

    document.getElementById("venue-name").textContent = bundle.venue.name;
    document.getElementById("venue-addr").textContent = bundle.venue.address || bundle.venue.description || "";
    const linksEl = document.getElementById("outdoor-links");
    if (bundle.outdoor_links?.google_maps_url) linksEl.innerHTML += '<a target="_blank" href="' + bundle.outdoor_links.google_maps_url + '">Google Maps</a>';
    if (bundle.outdoor_links?.apple_maps_url) linksEl.innerHTML += '<a target="_blank" href="' + bundle.outdoor_links.apple_maps_url + '">Apple Maps</a>';
    if (bundle.outdoor_links?.osm_url) linksEl.innerHTML += '<a target="_blank" href="' + bundle.outdoor_links.osm_url + '">OSM</a>';

    const map = L.map("map", { crs: L.CRS.Simple, minZoom: -2, maxZoom: 4, attributionControl: false });
    let overlay = null;
    const markersLayer = L.layerGroup().addTo(map);
    let activeFloor = floors.find(f => String(f.level_number) === params.get("floor")) || floors[floors.length - 1];
    let selectedSpot = spots.find(s => s.id === params.get("spot")) || null;

    function toLatLng(floor, x, y) {
      return [(1 - y) * floor.height_px, x * floor.width_px];
    }

    function renderFloors() {
      const el = document.getElementById("floors");
      el.innerHTML = "";
      floors.forEach(f => {
        const btn = document.createElement("button");
        btn.textContent = f.label;
        btn.className = activeFloor && activeFloor.id === f.id ? "active" : "";
        btn.onclick = () => { activeFloor = f; renderMap(); renderFloors(); };
        el.appendChild(btn);
      });
    }

    function renderMap() {
      if (!activeFloor) return;
      if (overlay) map.removeLayer(overlay);
      markersLayer.clearLayers();
      const bounds = [[0, 0], [activeFloor.height_px, activeFloor.width_px]];
      overlay = L.imageOverlay(activeFloor.image_url, bounds).addTo(map);
      map.fitBounds(bounds, { padding: [30, 30] });

      spots.filter(s => s.floor_id === activeFloor.id && s.x_norm != null && s.y_norm != null).forEach(s => {
        const sel = selectedSpot && selectedSpot.id === s.id;
        const icon = L.divIcon({
          className: "",
          html: '<div style="transform:translate(-50%,-50%);background:' + (sel ? '#4f46e5' : '#fff') + ';color:' + (sel ? '#fff' : '#18181b') + ';border:1px solid ' + (sel ? '#4338ca' : '#e4e4e7') + ';padding:4px 10px;border-radius:999px;font-size:12px;font-weight:600;box-shadow:0 3px 10px rgba(0,0,0,0.12);white-space:nowrap;">' + s.name + '</div>',
          iconSize: [0, 0]
        });
        const m = L.marker(toLatLng(activeFloor, s.x_norm, s.y_norm), { icon }).addTo(markersLayer);
        m.on("click", () => selectSpot(s));
      });
    }

    function closeDetail() {
      selectedSpot = null;
      document.getElementById("detail").className = "detail";
      document.getElementById("browse-pane").style.display = "flex";
      renderMap();
    }

    function selectSpot(s) {
      selectedSpot = s;
      if (s.floor_id && floorById[s.floor_id] && (!activeFloor || activeFloor.id !== s.floor_id)) {
        activeFloor = floorById[s.floor_id];
        renderFloors();
      }
      renderMap();
      document.getElementById("browse-pane").style.display = "none";
      const d = document.getElementById("detail");
      const fl = floorById[s.floor_id];
      d.className = "detail open";
      d.innerHTML = '<button class="back-btn" onclick="closeDetail()">← All Places</button>'
        + '<div style="margin-bottom:8px;"><span class="badge">' + (fl ? fl.label : '') + '</span><span class="badge">' + s.category + '</span></div>'
        + '<h2 style="margin:0 0 8px 0;font-size:18px;">' + s.name + '</h2>'
        + '<p style="margin:0;font-size:13px;line-height:1.5;color:#52525b;">' + (s.details || s.spatial_clues || '') + '</p>'
        + (s.thumbnail_url ? '<img src="' + s.thumbnail_url + '" />' : '')
        + (s.video_url ? '<video controls src="' + s.video_url + '#t=' + (s.video_start_sec || 0) + '"></video>' : '');
    }

    function renderList() {
      const q = document.getElementById("search").value.toLowerCase();
      const listEl = document.getElementById("spot-list");
      listEl.innerHTML = "";
      spots.filter(s => !q || s.name.toLowerCase().includes(q) || (s.details || "").toLowerCase().includes(q) || (s.category || "").toLowerCase().includes(q))
        .forEach(s => {
          const fl = floorById[s.floor_id];
          const div = document.createElement("div");
          div.className = "spot-item";
          div.innerHTML = '<h4>' + s.name + '</h4><span class="badge">' + (fl ? fl.label : 'Unassigned') + '</span><span class="badge">' + s.category + '</span>';
          div.onclick = () => selectSpot(s);
          listEl.appendChild(div);
        });
    }

    document.getElementById("search").oninput = renderList;
    renderFloors();
    renderMap();
    renderList();
    if (selectedSpot) selectSpot(selectedSpot);
  </script>
</body>
</html>`
