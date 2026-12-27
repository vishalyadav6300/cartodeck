import { useEffect, useRef } from "react";
import L from "leaflet";
import type { Connector, DirectionStep, Floor, Spot } from "../types";

interface Props {
  floor?: Floor;
  spots: Spot[];
  connectors?: Connector[];
  selectedSpotId?: string | null;
  directionSteps?: DirectionStep[];
  draggablePins?: boolean;
  onSelectSpot?: (spot: Spot) => void;
  onMoveSpot?: (spot: Spot, xNorm: number, yNorm: number) => void;
  onMapClick?: (xNorm: number, yNorm: number) => void;
  clickHint?: string;
}

function toLatLng(floor: Floor, xNorm: number, yNorm: number): L.LatLngExpression {
  return [(1 - yNorm) * floor.height_px, xNorm * floor.width_px];
}

function clampNorm(val: number): number {
  return Number(Math.min(1, Math.max(0, val)).toFixed(4));
}

function escapeHtml(str: string): string {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function categoryGlyph(cat: string): string {
  switch (cat) {
    case "entrance":
      return `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h4a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2h-4"/><polyline points="10 17 15 12 10 7"/><line x1="15" x2="3" y1="12" y2="12"/></svg>`;
    case "dining":
      return `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M17 8h1a4 4 0 1 1 0 8h-1"/><path d="M3 8h14v9a4 4 0 0 1-4 4H7a4 4 0 0 1-4-4Z"/></svg>`;
    case "restroom":
      return `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="5" r="2"/><path d="M9 20v-5l-1-4h8l-1 4v5"/></svg>`;
    case "retail":
      return `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M6 2 3 6v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2V6l-3-4Z"/><path d="M3 6h18"/></svg>`;
    case "service":
      return `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 16v-4"/><path d="M12 8h.01"/></svg>`;
    default:
      return `<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"><path d="M20 10c0 6-8 12-8 12s-8-6-8-12a8 8 0 0 1 16 0Z"/><circle cx="12" cy="10" r="3"/></svg>`;
  }
}

export function FloorMapCanvas({
  floor,
  spots,
  connectors = [],
  selectedSpotId,
  directionSteps = [],
  draggablePins = false,
  onSelectSpot,
  onMoveSpot,
  onMapClick,
  clickHint,
}: Props) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const mapRef = useRef<L.Map | null>(null);
  const overlayRef = useRef<L.ImageOverlay | null>(null);
  const layerRef = useRef<L.LayerGroup | null>(null);
  const activeFloorIdRef = useRef<string | null>(null);
  const onMapClickRef = useRef(onMapClick);
  const onMoveSpotRef = useRef(onMoveSpot);
  const floorRef = useRef(floor);

  onMapClickRef.current = onMapClick;
  onMoveSpotRef.current = onMoveSpot;
  floorRef.current = floor;

  useEffect(() => {
    if (!containerRef.current || mapRef.current) return;
    const map = L.map(containerRef.current, {
      crs: L.CRS.Simple,
      minZoom: -3,
      maxZoom: 4,
      zoomSnap: 0.25,
      zoomControl: false,
      attributionControl: false,
    });
    L.control.zoom({ position: "bottomright" }).addTo(map);

    const group = L.layerGroup().addTo(map);
    map.on("click", (e: L.LeafletMouseEvent) => {
      const f = floorRef.current;
      if (!f || !onMapClickRef.current) return;
      onMapClickRef.current(
        clampNorm(e.latlng.lng / f.width_px),
        clampNorm(1 - e.latlng.lat / f.height_px)
      );
    });
    mapRef.current = map;
    layerRef.current = group;

    return () => {
      map.remove();
      mapRef.current = null;
      layerRef.current = null;
      overlayRef.current = null;
    };
  }, []);

  useEffect(() => {
    const map = mapRef.current;
    if (!map || !floor || !floor.image_url) return;
    if (overlayRef.current) {
      map.removeLayer(overlayRef.current);
    }
    const bounds: L.LatLngBoundsExpression = [
      [0, 0],
      [floor.height_px, floor.width_px],
    ];
    overlayRef.current = L.imageOverlay(floor.image_url, bounds).addTo(map);
    if (activeFloorIdRef.current !== floor.id) {
      map.fitBounds(bounds, { padding: [36, 36] });
      activeFloorIdRef.current = floor.id;
    }
  }, [floor]);

  useEffect(() => {
    const layer = layerRef.current;
    const map = mapRef.current;
    if (!layer || !map || !floor) return;
    layer.clearLayers();

    connectors.forEach((c) => {
      c.nodes
        .filter((n) => n.floor_id === floor.id)
        .forEach((n) => {
          const iconSvg =
            c.connector_type === "elevator"
              ? `<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"><rect x="4" y="3" width="16" height="18" rx="3"/><path d="m9 10 3-3 3 3"/><path d="m9 14 3 3 3-3"/></svg>`
              : `<svg width="11" height="11" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4"><path d="M4 20h4v-4h4v-4h4V8h4"/></svg>`;
          const icon = L.divIcon({
            className: "",
            html: `<div style="transform:translate(-50%,-50%);display:inline-flex;align-items:center;gap:4px;background:#ffffff;color:#4338ca;border:1.5px solid #c7d2fe;font-size:11px;font-weight:600;padding:3px 8px;border-radius:999px;box-shadow:0 2px 8px rgba(15,23,42,0.12);white-space:nowrap;">${iconSvg}<span>${escapeHtml(c.shaft_code)}</span></div>`,
            iconSize: [0, 0],
          });
          L.marker(toLatLng(floor, n.x_norm, n.y_norm), { icon, interactive: false }).addTo(layer);
        });
    });

    directionSteps
      .filter((st) => st.floor_id === floor.id && (st.action === "walk" || st.action === "arrive"))
      .forEach((st) => {
        const pts: L.LatLngExpression[] = [
          toLatLng(floor, st.from_x, st.from_y),
          toLatLng(floor, st.to_x, st.to_y),
        ];
        L.polyline(pts, { color: "#ffffff", weight: 8, opacity: 0.9 }).addTo(layer);
        L.polyline(pts, { color: "#4f46e5", weight: 4, dashArray: "7 6", opacity: 0.95 }).addTo(layer);
      });

    spots
      .filter((s) => s.floor_id === floor.id && s.x_norm != null && s.y_norm != null)
      .forEach((s) => {
        const isSelected = s.id === selectedSpotId;
        const badgeBg = isSelected
          ? "#4f46e5"
          : s.is_entrance
          ? "#0f766e"
          : s.verified
          ? "#18181b"
          : "#b45309";
        const pillBg = isSelected ? "#4f46e5" : "#ffffff";
        const pillText = isSelected ? "#ffffff" : "#18181b";
        const pillBorder = isSelected ? "#4338ca" : "#e4e4e7";

        const icon = L.divIcon({
          className: "",
          html: `<div class="cd-pin-wrap" style="transform:translate(-50%,-50%);display:inline-flex;align-items:center;cursor:${draggablePins ? "grab" : "pointer"};">
            <div class="cd-pin-pill" style="display:inline-flex;align-items:center;gap:6px;background:${pillBg};color:${pillText};border:1px solid ${pillBorder};border-radius:999px;padding:3px 9px 3px 3px;box-shadow:${isSelected ? "0 0 0 4px rgba(79,70,229,0.22), 0 8px 20px rgba(15,23,42,0.22)" : "0 3px 10px rgba(15,23,42,0.12)"};transition:all 140ms ease;white-space:nowrap;">
              <span style="display:inline-flex;align-items:center;justify-content:center;width:22px;height:22px;border-radius:999px;background:${isSelected ? "rgba(255,255,255,0.22)" : badgeBg};color:#ffffff;">${categoryGlyph(s.category)}</span>
              <span style="font-size:12px;font-weight:600;letter-spacing:-0.01em;">${escapeHtml(s.name)}</span>
            </div>
          </div>`,
          iconSize: [0, 0],
        });

        const marker = L.marker(toLatLng(floor, s.x_norm!, s.y_norm!), {
          icon,
          draggable: draggablePins,
          zIndexOffset: isSelected ? 500 : 0,
        }).addTo(layer);

        marker.on("click", (ev) => {
          L.DomEvent.stopPropagation(ev);
          onSelectSpot?.(s);
        });

        if (draggablePins) {
          marker.on("dragend", () => {
            const ll = marker.getLatLng();
            onMoveSpotRef.current?.(
              s,
              clampNorm(ll.lng / floor.width_px),
              clampNorm(1 - ll.lat / floor.height_px)
            );
          });
        }
      });
  }, [floor, spots, connectors, selectedSpotId, directionSteps, draggablePins, onSelectSpot]);

  if (!floor) {
    return (
      <div className="flex h-full items-center justify-center bg-zinc-100 px-6 text-center">
        <div className="max-w-sm rounded-2xl border border-zinc-200 bg-white p-6 shadow-sm">
          <p className="text-sm font-semibold text-zinc-900">No floorplan loaded yet</p>
          <p className="mt-1.5 text-xs leading-relaxed text-zinc-500">
            Upload a floorplan image from the left panel, or upload a walkthrough video to auto-generate schematic floorplans.
          </p>
        </div>
      </div>
    );
  }

  return (
    <div className="relative h-full w-full">
      <div ref={containerRef} className="h-full w-full" />
      {clickHint && (
        <div className="pointer-events-none absolute left-1/2 top-4 z-[900] -translate-x-1/2 rounded-full border border-zinc-700/80 bg-zinc-900/95 px-4 py-1.5 text-xs font-medium text-zinc-100 shadow-lg backdrop-blur">
          {clickHint}
        </div>
      )}
    </div>
  );
}
