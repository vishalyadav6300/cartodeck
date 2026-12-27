import { useEffect, useMemo, useRef, useState } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import {
  Accessibility,
  ArrowLeft,
  Check,
  Compass,
  Copy,
  Download,
  ExternalLink,
  MapPin,
  Navigation,
  QrCode,
  Search,
  X,
} from "lucide-react";
import { QRCodeSVG } from "qrcode.react";
import { api } from "../api";
import { FloorMapCanvas } from "../components/FloorMapCanvas";
import type { DirectionStep, Spot, VenueBundle } from "../types";

export function PublicMapPage() {
  const { slug = "" } = useParams();
  const [searchParams, setSearchParams] = useSearchParams();
  const [bundle, setBundle] = useState<VenueBundle | null>(null);
  const [activeFloorId, setActiveFloorId] = useState("");
  const [selectedSpotId, setSelectedSpotId] = useState<string | null>(null);
  const [fromSpotId, setFromSpotId] = useState<string>("");
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("all");
  const [accessible, setAccessible] = useState(false);
  const [steps, setSteps] = useState<DirectionStep[]>([]);
  const [dirError, setDirError] = useState("");
  const [showQR, setShowQR] = useState(false);
  const [copied, setCopied] = useState(false);
  const [error, setError] = useState("");
  const videoRef = useRef<HTMLVideoElement | null>(null);

  useEffect(() => {
    api
      .getPublicVenue(slug)
      .then((data) => {
        setBundle(data);
        const floorsDesc = [...data.floors].sort((a, b) => b.level_number - a.level_number);
        const floorParam = searchParams.get("floor");
        const spotParam = searchParams.get("spot");
        const fromParam = searchParams.get("from");
        const matchedSpot = spotParam ? data.spots.find((s) => s.id === spotParam) : undefined;
        const matchedFloor =
          (matchedSpot?.floor_id && data.floors.find((f) => f.id === matchedSpot.floor_id)) ||
          (floorParam ? data.floors.find((f) => String(f.level_number) === floorParam) : undefined) ||
          floorsDesc[floorsDesc.length - 1];

        const defaultEntrance =
          (fromParam && data.spots.find((s) => s.id === fromParam)?.id) ||
          data.spots.find((s) => s.is_entrance && s.floor_id)?.id ||
          "";

        setFromSpotId(defaultEntrance);
        if (matchedFloor) setActiveFloorId(matchedFloor.id);
        if (matchedSpot) setSelectedSpotId(matchedSpot.id);
      })
      .catch((e) => setError((e as Error).message));
  }, [slug]);

  const floorsDesc = useMemo(
    () => [...(bundle?.floors || [])].sort((a, b) => b.level_number - a.level_number),
    [bundle?.floors]
  );
  const activeFloor = floorsDesc.find((f) => f.id === activeFloorId) || floorsDesc[0];
  const selectedSpot = bundle?.spots.find((s) => s.id === selectedSpotId) || null;

  useEffect(() => {
    if (videoRef.current && selectedSpot?.video_url) {
      videoRef.current.currentTime = selectedSpot.video_start_sec || 0;
    }
  }, [selectedSpot?.id]);

  const filteredSpots = useMemo(() => {
    const q = query.trim().toLowerCase();
    return (bundle?.spots || []).filter((s) => {
      if (category !== "all" && s.category !== category) return false;
      if (!q) return true;
      return (
        s.name.toLowerCase().includes(q) ||
        s.details.toLowerCase().includes(q) ||
        s.category.toLowerCase().includes(q)
      );
    });
  }, [bundle?.spots, query, category]);

  function selectSpot(s: Spot) {
    setSelectedSpotId(s.id);
    setSteps([]);
    setDirError("");
    if (s.floor_id) {
      setActiveFloorId(s.floor_id);
      const fl = bundle?.floors.find((f) => f.id === s.floor_id);
      if (fl) {
        setSearchParams({ floor: String(fl.level_number), spot: s.id });
      }
    }
  }

  async function loadDirections() {
    if (!selectedSpot || !slug) return;
    setDirError("");
    try {
      const res = await api.getDirections(slug, selectedSpot.id, fromSpotId || undefined, accessible);
      setSteps(res.steps);
      if (res.steps[0]?.floor_id) {
        setActiveFloorId(res.steps[0].floor_id);
      }
    } catch (e) {
      setDirError((e as Error).message);
    }
  }

  function copyLink() {
    navigator.clipboard?.writeText(window.location.href);
    setCopied(true);
    setTimeout(() => setCopied(false), 1800);
  }

  if (error) {
    return (
      <div className="flex h-screen items-center justify-center bg-zinc-50 p-6 text-center">
        <div className="max-w-sm rounded-2xl border border-zinc-200 bg-white p-6 shadow-sm">
          <p className="text-sm font-semibold text-zinc-900">Unable to load map</p>
          <p className="mt-1 text-xs text-zinc-500">{error}</p>
        </div>
      </div>
    );
  }

  if (!bundle) {
    return (
      <div className="flex h-screen items-center justify-center bg-zinc-50 text-sm text-zinc-500">
        Loading interactive map...
      </div>
    );
  }

  const shareURL = window.location.href;
  const selectedFloor = bundle.floors.find((f) => f.id === selectedSpot?.floor_id);

  return (
    <div className="flex h-screen flex-col bg-zinc-50 text-zinc-900">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-200 bg-white px-5 py-3">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-zinc-900 text-white shadow-sm">
            <Compass className="h-4.5 w-4.5" />
          </div>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-sm font-bold tracking-tight text-zinc-950">{bundle.venue.name}</h1>
              <span className="rounded-full bg-zinc-100 px-2 py-0.5 text-[11px] font-medium text-zinc-600">
                {bundle.floors.length} {bundle.floors.length === 1 ? "floor" : "floors"}
              </span>
            </div>
            <p className="text-xs text-zinc-500">{bundle.venue.address || bundle.venue.description || "Interactive indoor directory"}</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs">
          {bundle.outdoor_links.google_maps_url && (
            <a
              href={bundle.outdoor_links.google_maps_url}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 font-medium text-zinc-700 transition hover:bg-zinc-50"
            >
              Google Maps <ExternalLink className="h-3 w-3 text-zinc-400" />
            </a>
          )}
          {bundle.outdoor_links.apple_maps_url && (
            <a
              href={bundle.outdoor_links.apple_maps_url}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 font-medium text-zinc-700 transition hover:bg-zinc-50"
            >
              Apple Maps <ExternalLink className="h-3 w-3 text-zinc-400" />
            </a>
          )}
          {bundle.outdoor_links.osm_url && (
            <a
              href={bundle.outdoor_links.osm_url}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1 rounded-lg border border-zinc-200 bg-white px-2.5 py-1.5 font-medium text-zinc-700 transition hover:bg-zinc-50"
            >
              OSM <ExternalLink className="h-3 w-3 text-zinc-400" />
            </a>
          )}
          <button
            onClick={() => setShowQR(true)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-200 bg-white px-3 py-1.5 font-medium text-zinc-700 transition hover:bg-zinc-50"
          >
            <QrCode className="h-3.5 w-3.5" /> Share
          </button>
          <a
            href={api.exportUrl(bundle.venue.id)}
            className="inline-flex items-center gap-1.5 rounded-lg bg-zinc-900 px-3 py-1.5 font-medium text-white transition hover:bg-zinc-800"
          >
            <Download className="h-3.5 w-3.5" /> Offline .zip
          </a>
        </div>
      </header>

      <div className="grid min-h-0 flex-1 md:grid-cols-[360px_1fr]">
        {/* Docked Left Wayfinding Panel (keeps floorplan 100% unobstructed) */}
        <aside className="flex min-h-0 flex-col border-r border-zinc-200 bg-white">
          {!selectedSpot ? (
            <>
              <div className="border-b border-zinc-200 p-4">
                <div className="relative">
                  <Search className="absolute left-3 top-2.5 h-4 w-4 text-zinc-400" />
                  <input
                    value={query}
                    onChange={(e) => setQuery(e.target.value)}
                    placeholder="Search places across all floors..."
                    className="w-full rounded-xl border border-zinc-300 bg-zinc-50 py-2 pl-9 pr-3 text-sm text-zinc-900 placeholder:text-zinc-400 focus:border-indigo-600 focus:bg-white focus:outline-none"
                  />
                </div>
                <div className="mt-3 flex flex-wrap gap-1.5">
                  {["all", "entrance", "dining", "retail", "service", "restroom"].map((cat) => (
                    <button
                      key={cat}
                      onClick={() => setCategory(cat)}
                      className={`rounded-full px-2.5 py-1 text-[11px] font-medium capitalize transition ${
                        category === cat
                          ? "bg-zinc-900 text-white"
                          : "bg-zinc-100 text-zinc-600 hover:bg-zinc-200/70"
                      }`}
                    >
                      {cat}
                    </button>
                  ))}
                </div>
              </div>

              <div className="min-h-0 flex-1 space-y-2 overflow-y-auto p-3.5">
                {filteredSpots.length === 0 ? (
                  <p className="py-10 text-center text-xs text-zinc-400">No matching places found.</p>
                ) : (
                  filteredSpots.map((sp) => {
                    const fl = bundle.floors.find((f) => f.id === sp.floor_id);
                    return (
                      <button
                        key={sp.id}
                        type="button"
                        onClick={() => selectSpot(sp)}
                        className="group flex w-full items-start justify-between gap-3 rounded-xl border border-zinc-200 bg-white p-3.5 text-left transition hover:border-indigo-300 hover:bg-indigo-50/30"
                      >
                        <div className="min-w-0">
                          <div className="flex items-center gap-2">
                            <MapPin className="h-3.5 w-3.5 shrink-0 text-zinc-400 group-hover:text-indigo-600" />
                            <span className="truncate text-sm font-semibold text-zinc-900">{sp.name}</span>
                          </div>
                          {sp.details && <p className="mt-1 line-clamp-2 pl-5 text-xs text-zinc-500">{sp.details}</p>}
                          <div className="mt-2 flex items-center gap-1.5 pl-5">
                            {fl && (
                              <span className="rounded-md bg-zinc-100 px-2 py-0.5 text-[11px] font-medium text-zinc-700">
                                {fl.label}
                              </span>
                            )}
                            <span className="rounded-md bg-zinc-50 px-2 py-0.5 text-[11px] capitalize text-zinc-500 ring-1 ring-inset ring-zinc-200">
                              {sp.category}
                            </span>
                          </div>
                        </div>
                      </button>
                    );
                  })
                )}
              </div>
            </>
          ) : (
            <div className="flex min-h-0 flex-1 flex-col overflow-y-auto">
              <div className="flex items-center justify-between border-b border-zinc-200 px-4 py-3">
                <button
                  onClick={() => {
                    setSelectedSpotId(null);
                    setSteps([]);
                    setDirError("");
                  }}
                  className="inline-flex items-center gap-1.5 text-xs font-semibold text-zinc-600 hover:text-zinc-950"
                >
                  <ArrowLeft className="h-3.5 w-3.5" /> All Places
                </button>
                <button
                  onClick={copyLink}
                  className="inline-flex items-center gap-1 rounded-lg border border-zinc-200 px-2.5 py-1 text-[11px] font-medium text-zinc-600 hover:bg-zinc-50"
                >
                  {copied ? <Check className="h-3 w-3 text-emerald-600" /> : <Copy className="h-3 w-3" />}
                  {copied ? "Copied" : "Copy Link"}
                </button>
              </div>

              <div className="space-y-4 p-4">
                <div>
                  <div className="flex flex-wrap items-center gap-1.5">
                    {selectedFloor && (
                      <span className="rounded-md bg-indigo-50 px-2 py-0.5 text-[11px] font-semibold text-indigo-700">
                        {selectedFloor.label}
                      </span>
                    )}
                    <span className="rounded-md bg-zinc-100 px-2 py-0.5 text-[11px] font-medium capitalize text-zinc-600">
                      {selectedSpot.category}
                    </span>
                  </div>
                  <h2 className="mt-2 text-lg font-bold tracking-tight text-zinc-950">{selectedSpot.name}</h2>
                  {(selectedSpot.details || selectedSpot.spatial_clues) && (
                    <p className="mt-1.5 text-xs leading-relaxed text-zinc-600">
                      {selectedSpot.details || selectedSpot.spatial_clues}
                    </p>
                  )}
                  {selectedSpot.visible_signage && (
                    <p className="mt-2 rounded-lg bg-zinc-50 px-2.5 py-1.5 text-[11px] text-zinc-600 ring-1 ring-inset ring-zinc-200">
                      <strong className="font-semibold text-zinc-800">Signage:</strong> {selectedSpot.visible_signage}
                    </p>
                  )}
                </div>

                {selectedSpot.thumbnail_url && !selectedSpot.video_url && (
                  <img
                    src={selectedSpot.thumbnail_url}
                    alt={selectedSpot.name}
                    className="max-h-44 w-full rounded-xl border border-zinc-200 object-cover"
                  />
                )}

                {selectedSpot.video_url && (
                  <div className="overflow-hidden rounded-xl border border-zinc-200 bg-black">
                    <video
                      ref={videoRef}
                      controls
                      src={`${selectedSpot.video_url}#t=${selectedSpot.video_start_sec || 0}`}
                      className="max-h-48 w-full"
                    />
                  </div>
                )}

                <div className="rounded-xl border border-zinc-200 bg-zinc-50/70 p-3.5">
                  <label className="block text-[11px] font-semibold uppercase tracking-wider text-zinc-500">
                    Start From
                  </label>
                  <select
                    value={fromSpotId}
                    onChange={(e) => setFromSpotId(e.target.value)}
                    className="mt-1.5 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs text-zinc-800"
                  >
                    <option value="">Main Entrance (Default)</option>
                    {bundle.spots
                      .filter((s) => s.id !== selectedSpot.id && s.floor_id)
                      .map((s) => (
                        <option key={s.id} value={s.id}>
                          {s.name} ({bundle.floors.find((f) => f.id === s.floor_id)?.label})
                        </option>
                      ))}
                  </select>

                  <div className="mt-3 flex items-center gap-2">
                    <button
                      onClick={loadDirections}
                      className="inline-flex flex-1 items-center justify-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-2 text-xs font-semibold text-white shadow-sm transition hover:bg-indigo-700"
                    >
                      <Navigation className="h-3.5 w-3.5" /> Show Indoor Route
                    </button>
                    <button
                      onClick={() => setAccessible((a) => !a)}
                      title="Wheelchair-accessible route (elevator only)"
                      className={`inline-flex items-center gap-1 rounded-lg border px-2.5 py-2 text-xs font-medium transition ${
                        accessible
                          ? "border-indigo-600 bg-indigo-50 text-indigo-700"
                          : "border-zinc-300 bg-white text-zinc-600 hover:bg-zinc-50"
                      }`}
                    >
                      <Accessibility className="h-3.5 w-3.5" />
                    </button>
                  </div>

                  {dirError && <p className="mt-2.5 text-xs font-medium text-amber-700">{dirError}</p>}

                  {steps.length > 0 && (
                    <ol className="mt-3.5 space-y-2 border-t border-zinc-200 pt-3">
                      {steps.map((st, idx) => (
                        <li key={idx}>
                          <button
                            onClick={() => setActiveFloorId(st.floor_id)}
                            className={`flex w-full items-start gap-2.5 rounded-lg p-2 text-left text-xs transition ${
                              activeFloor?.id === st.floor_id ? "bg-white shadow-sm ring-1 ring-zinc-200" : "hover:bg-white/60"
                            }`}
                          >
                            <span className="flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-indigo-600 text-[10px] font-bold text-white">
                              {idx + 1}
                            </span>
                            <div>
                              <p className="font-medium text-zinc-900">{st.instruction}</p>
                              <p className="text-[11px] text-zinc-500">{st.floor_label}</p>
                            </div>
                          </button>
                        </li>
                      ))}
                    </ol>
                  )}
                </div>
              </div>
            </div>
          )}
        </aside>

        {/* Unobstructed Interactive Map Canvas */}
        <section className="relative min-h-[420px]">
          <FloorMapCanvas
            floor={activeFloor}
            spots={bundle.spots}
            connectors={bundle.connectors}
            selectedSpotId={selectedSpotId}
            directionSteps={steps}
            onSelectSpot={selectSpot}
          />

          {floorsDesc.length > 0 && (
            <div className="absolute right-4 top-4 z-[900] flex flex-col gap-1 rounded-xl border border-zinc-200 bg-white/95 p-1.5 shadow-lg backdrop-blur">
              {floorsDesc.map((f) => (
                <button
                  key={f.id}
                  onClick={() => setActiveFloorId(f.id)}
                  className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                    activeFloor?.id === f.id
                      ? "bg-zinc-900 text-white shadow-sm"
                      : "text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900"
                  }`}
                >
                  {f.label}
                </button>
              ))}
            </div>
          )}
        </section>
      </div>

      {showQR && (
        <div className="fixed inset-0 z-[1200] flex items-center justify-center bg-zinc-950/50 p-4 backdrop-blur-xs">
          <div className="w-full max-w-sm rounded-2xl border border-zinc-200 bg-white p-6 text-center shadow-2xl">
            <div className="flex items-center justify-between">
              <h3 className="text-sm font-bold text-zinc-950">Share Direct Map Link</h3>
              <button onClick={() => setShowQR(false)} className="rounded-lg p-1 text-zinc-400 hover:bg-zinc-100">
                <X className="h-4 w-4" />
              </button>
            </div>
            <div className="my-5 flex justify-center rounded-xl border border-zinc-100 bg-zinc-50 p-4">
              <QRCodeSVG value={shareURL} size={176} />
            </div>
            <p className="break-all rounded-lg border border-zinc-200 bg-zinc-50 p-2.5 text-[11px] text-zinc-600">
              {shareURL}
            </p>
            <button
              onClick={copyLink}
              className="mt-4 w-full rounded-xl bg-zinc-900 py-2 text-xs font-semibold text-white hover:bg-zinc-800"
            >
              {copied ? "Copied to Clipboard" : "Copy Link"}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}
