import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useParams } from "react-router-dom";
import {
  ArrowLeft,
  Check,
  Download,
  ExternalLink,
  Layers,
  MapPin,
  Plus,
  Route,
  Sparkles,
  Trash2,
  Upload,
  Video,
  X,
} from "lucide-react";
import { api } from "../api";
import { FloorMapCanvas } from "../components/FloorMapCanvas";
import type { ConnectorNode, Spot, VenueBundle } from "../types";

type StudioTab = "media" | "spots" | "connectors";

export function AdminBuilderPage() {
  const { id = "" } = useParams();
  const [bundle, setBundle] = useState<VenueBundle | null>(null);
  const [tab, setTab] = useState<StudioTab>("media");
  const [activeFloorId, setActiveFloorId] = useState<string>("");
  const [selectedSpotId, setSelectedSpotId] = useState<string | null>(null);

  // Inline new-spot draft (replaces browser prompt)
  const [draftPin, setDraftPin] = useState<{ x: number; y: number } | null>(null);
  const [draftName, setDraftName] = useState("");
  const [draftCat, setDraftCat] = useState("general");
  const [draftDetails, setDraftDetails] = useState("");
  const [draftEntrance, setDraftEntrance] = useState(false);

  // Floor upload state
  const [levelNum, setLevelNum] = useState(0);
  const [floorLabel, setFloorLabel] = useState("Ground Floor");
  const [autoScan, setAutoScan] = useState(false);
  const [floorFile, setFloorFile] = useState<File | null>(null);

  // Video upload state
  const [videoFile, setVideoFile] = useState<File | null>(null);
  const [videoFloorId, setVideoFloorId] = useState("");

  // Connector builder state
  const [shaftCode, setShaftCode] = useState("ELEVATOR_A");
  const [connType, setConnType] = useState<"elevator" | "stairs" | "escalator">("elevator");
  const [pendingConnNodes, setPendingConnNodes] = useState<ConnectorNode[]>([]);
  const [placingConnector, setPlacingConnector] = useState(false);

  const [statusMsg, setStatusMsg] = useState("");
  const [error, setError] = useState("");

  const load = useCallback(async () => {
    if (!id) return;
    try {
      const data = await api.getVenue(id);
      setBundle(data);
      setActiveFloorId((prev) => {
        if (prev && data.floors.some((f) => f.id === prev)) return prev;
        return data.floors[0]?.id || "";
      });
    } catch (e) {
      setError((e as Error).message);
    }
  }, [id]);

  useEffect(() => {
    load();
  }, [load]);

  useEffect(() => {
    const hasActiveJob = bundle?.jobs?.some((j) => j.status === "PENDING" || j.status === "PROCESSING");
    if (!hasActiveJob) return;
    const timer = setInterval(load, 2500);
    return () => clearInterval(timer);
  }, [bundle?.jobs, load]);

  const floorsDesc = useMemo(
    () => [...(bundle?.floors || [])].sort((a, b) => b.level_number - a.level_number),
    [bundle?.floors]
  );
  const activeFloor = floorsDesc.find((f) => f.id === activeFloorId) || floorsDesc[0];
  const selectedSpot = bundle?.spots.find((s) => s.id === selectedSpotId) || null;

  async function handleFloorUpload(e: React.FormEvent) {
    e.preventDefault();
    if (!floorFile) return;
    setError("");
    try {
      const res = await api.uploadFloor(id, levelNum, floorLabel, floorFile, autoScan);
      setFloorFile(null);
      setActiveFloorId(res.floor.id);
      setLevelNum((n) => n + 1);
      setFloorLabel(`Floor ${levelNum + 1}`);
      setStatusMsg(autoScan ? "Floor uploaded and queued for AI pin detection." : "Floor uploaded. Switch to Spots or click the map to pin places.");
      setTab("spots");
      await load();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  async function handleVideoUpload(e: React.FormEvent) {
    e.preventDefault();
    if (!videoFile) return;
    setError("");
    try {
      await api.uploadVideo(id, videoFile, videoFloorId || undefined);
      setVideoFile(null);
      setStatusMsg("Walkthrough video uploaded. Extracting places and floorplans...");
      await load();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  async function handleMapClick(xNorm: number, yNorm: number) {
    if (!activeFloor) return;
    if (placingConnector) {
      setPendingConnNodes((prev) => [
        ...prev.filter((n) => n.floor_id !== activeFloor.id),
        { floor_id: activeFloor.id, x_norm: xNorm, y_norm: yNorm },
      ]);
      setStatusMsg(`Placed ${shaftCode} node on ${activeFloor.label}. Switch floors to add another level.`);
      return;
    }

    if (selectedSpot && selectedSpot.x_norm == null) {
      await api.updateSpot(selectedSpot.id, {
        floor_id: activeFloor.id,
        x_norm: xNorm,
        y_norm: yNorm,
        verified: true,
      });
      setStatusMsg(`Pinned "${selectedSpot.name}" on ${activeFloor.label}. Drag pin anytime to adjust.`);
      await load();
      return;
    }

    setTab("spots");
    setSelectedSpotId(null);
    setDraftPin({ x: xNorm, y: yNorm });
    setDraftName("");
    setDraftCat("general");
    setDraftDetails("");
    setDraftEntrance(false);
  }

  async function handleCreateDraftSpot(e: React.FormEvent) {
    e.preventDefault();
    if (!activeFloor || !draftPin || !draftName.trim()) return;
    const created = await api.createSpot(id, {
      floor_id: activeFloor.id,
      name: draftName.trim(),
      category: draftCat,
      details: draftDetails.trim(),
      x_norm: draftPin.x,
      y_norm: draftPin.y,
      is_entrance: draftEntrance,
      verified: true,
    });
    setDraftPin(null);
    setSelectedSpotId(created.id);
    setStatusMsg(`Added "${created.name}" on ${activeFloor.label}.`);
    await load();
  }

  async function handleMoveSpot(spot: Spot, xNorm: number, yNorm: number) {
    await api.updateSpot(spot.id, { x_norm: xNorm, y_norm: yNorm, verified: true });
    setStatusMsg(`Moved "${spot.name}".`);
    await load();
  }

  async function handleSaveSpot(spot: Spot) {
    await api.updateSpot(spot.id, {
      name: spot.name,
      category: spot.category,
      details: spot.details,
      floor_id: spot.floor_id ?? undefined,
      is_entrance: spot.is_entrance,
      verified: true,
    });
    setStatusMsg(`Saved "${spot.name}".`);
    await load();
  }

  async function handleSaveConnector() {
    if (pendingConnNodes.length < 2) {
      setError("Place the connector on at least 2 floors before saving.");
      return;
    }
    await api.createConnector(id, {
      shaft_code: shaftCode,
      connector_type: connType,
      nodes: pendingConnNodes,
    });
    setPendingConnNodes([]);
    setPlacingConnector(false);
    setStatusMsg(`Linked ${shaftCode} across ${pendingConnNodes.length} floors.`);
    await load();
  }

  async function handlePublish() {
    setError("");
    try {
      const res = await api.publishVenue(id);
      setStatusMsg(`Published! Share URL: ${window.location.origin}${res.share_path}`);
      await load();
    } catch (err) {
      setError((err as Error).message);
    }
  }

  if (!bundle) {
    return <div className="flex h-screen items-center justify-center bg-zinc-50 text-sm text-zinc-500">Loading studio...</div>;
  }

  const clickHint = placingConnector
    ? `Click map to place ${shaftCode} on ${activeFloor?.label}`
    : selectedSpot && selectedSpot.x_norm == null
    ? `Click map to place "${selectedSpot.name}" on ${activeFloor?.label}`
    : activeFloor
    ? `Click map to drop a new pin, or drag existing pins on ${activeFloor.label}`
    : undefined;

  return (
    <div className="flex h-screen flex-col bg-zinc-50 text-zinc-900">
      <header className="flex flex-wrap items-center justify-between gap-3 border-b border-zinc-200 bg-white px-5 py-3">
        <div className="flex items-center gap-3">
          <Link
            to="/"
            className="inline-flex h-8 w-8 items-center justify-center rounded-lg border border-zinc-200 text-zinc-600 transition hover:bg-zinc-50"
            title="Back to spaces"
          >
            <ArrowLeft className="h-4 w-4" />
          </Link>
          <div>
            <div className="flex items-center gap-2">
              <h1 className="text-sm font-bold tracking-tight text-zinc-950">{bundle.venue.name}</h1>
              <span
                className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                  bundle.venue.published
                    ? "bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-200"
                    : "bg-zinc-100 text-zinc-600"
                }`}
              >
                {bundle.venue.published ? "Published" : "Draft"}
              </span>
            </div>
            <p className="text-xs text-zinc-500">{bundle.venue.address || "Multi-floor map studio"}</p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <a
            href={api.exportUrl(id)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-200 bg-white px-3 py-1.5 text-xs font-medium text-zinc-700 transition hover:bg-zinc-50"
          >
            <Download className="h-3.5 w-3.5" /> Export .zip
          </a>
          {bundle.venue.published && (
            <Link
              to={`/v/${bundle.venue.slug}`}
              className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-200 bg-zinc-50 px-3 py-1.5 text-xs font-medium text-zinc-700 transition hover:bg-zinc-100"
            >
              View Live Map <ExternalLink className="h-3.5 w-3.5" />
            </Link>
          )}
          <button
            onClick={handlePublish}
            className="inline-flex items-center gap-1.5 rounded-lg bg-zinc-900 px-3.5 py-1.5 text-xs font-semibold text-white shadow-sm transition hover:bg-zinc-800"
          >
            <Check className="h-3.5 w-3.5" />
            {bundle.venue.published ? "Republish" : "Publish Map"}
          </button>
        </div>
      </header>

      {(error || statusMsg) && (
        <div
          className={`flex items-center justify-between border-b px-5 py-2 text-xs font-medium ${
            error ? "border-red-200 bg-red-50 text-red-700" : "border-indigo-100 bg-indigo-50/70 text-indigo-900"
          }`}
        >
          <span>{error || statusMsg}</span>
          <button
            onClick={() => {
              setError("");
              setStatusMsg("");
            }}
            className="rounded p-0.5 opacity-60 hover:opacity-100"
          >
            <X className="h-3.5 w-3.5" />
          </button>
        </div>
      )}

      <div className="grid min-h-0 flex-1 lg:grid-cols-[380px_1fr]">
        {/* Left Studio Panel */}
        <aside className="flex min-h-0 flex-col border-r border-zinc-200 bg-white">
          <div className="grid grid-cols-3 gap-1 border-b border-zinc-200 bg-zinc-50/80 p-1.5">
            <button
              onClick={() => {
                setTab("media");
                setPlacingConnector(false);
              }}
              className={`rounded-lg py-1.5 text-xs font-semibold transition ${
                tab === "media" ? "bg-white text-zinc-950 shadow-sm ring-1 ring-zinc-200" : "text-zinc-500 hover:text-zinc-800"
              }`}
            >
              Media ({floorsDesc.length})
            </button>
            <button
              onClick={() => {
                setTab("spots");
                setPlacingConnector(false);
              }}
              className={`rounded-lg py-1.5 text-xs font-semibold transition ${
                tab === "spots" ? "bg-white text-zinc-950 shadow-sm ring-1 ring-zinc-200" : "text-zinc-500 hover:text-zinc-800"
              }`}
            >
              Spots ({bundle.spots.length})
            </button>
            <button
              onClick={() => setTab("connectors")}
              className={`rounded-lg py-1.5 text-xs font-semibold transition ${
                tab === "connectors" ? "bg-white text-zinc-950 shadow-sm ring-1 ring-zinc-200" : "text-zinc-500 hover:text-zinc-800"
              }`}
            >
              Links ({bundle.connectors.length})
            </button>
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto p-4">
            {tab === "media" && (
              <div className="space-y-5">
                <form onSubmit={handleFloorUpload} className="rounded-xl border border-zinc-200 bg-zinc-50/50 p-4">
                  <h2 className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-zinc-700">
                    <Layers className="h-3.5 w-3.5 text-indigo-600" /> Upload Floorplan Image
                  </h2>
                  <div className="mt-3 grid grid-cols-3 gap-2">
                    <div>
                      <label className="text-[11px] font-medium text-zinc-500">Level</label>
                      <input
                        type="number"
                        value={levelNum}
                        onChange={(e) => setLevelNum(Number(e.target.value))}
                        className="mt-1 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                      />
                    </div>
                    <div className="col-span-2">
                      <label className="text-[11px] font-medium text-zinc-500">Floor Name</label>
                      <input
                        value={floorLabel}
                        onChange={(e) => setFloorLabel(e.target.value)}
                        placeholder="Ground Floor"
                        className="mt-1 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                      />
                    </div>
                  </div>
                  <input
                    type="file"
                    accept="image/*"
                    onChange={(e) => setFloorFile(e.target.files?.[0] || null)}
                    className="mt-3 block w-full text-xs text-zinc-600 file:mr-3 file:rounded-lg file:border file:border-zinc-200 file:bg-white file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-zinc-700 hover:file:bg-zinc-50"
                  />
                  <label className="mt-3 flex items-center gap-2 text-xs text-zinc-600">
                    <input type="checkbox" checked={autoScan} onChange={(e) => setAutoScan(e.target.checked)} />
                    <Sparkles className="h-3.5 w-3.5 text-indigo-600" /> Auto-detect rooms with AI worker
                  </label>
                  <button
                    type="submit"
                    disabled={!floorFile}
                    className="mt-3 inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-zinc-900 px-3 py-2 text-xs font-semibold text-white transition hover:bg-zinc-800 disabled:opacity-40"
                  >
                    <Upload className="h-3.5 w-3.5" /> Add Floorplan
                  </button>
                </form>

                <form onSubmit={handleVideoUpload} className="rounded-xl border border-zinc-200 bg-zinc-50/50 p-4">
                  <h2 className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-zinc-700">
                    <Video className="h-3.5 w-3.5 text-indigo-600" /> Walkthrough Video
                  </h2>
                  <p className="mt-1 text-xs leading-relaxed text-zinc-500">
                    Upload a walkthrough video to extract places and auto-generate schematic floorplans when none are uploaded.
                  </p>
                  <select
                    value={videoFloorId}
                    onChange={(e) => setVideoFloorId(e.target.value)}
                    className="mt-3 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                  >
                    <option value="">Multi-floor / Auto-generate floorplans</option>
                    {floorsDesc.map((f) => (
                      <option key={f.id} value={f.id}>
                        Target {f.label}
                      </option>
                    ))}
                  </select>
                  <input
                    type="file"
                    accept="video/*"
                    onChange={(e) => setVideoFile(e.target.files?.[0] || null)}
                    className="mt-3 block w-full text-xs text-zinc-600 file:mr-3 file:rounded-lg file:border file:border-zinc-200 file:bg-white file:px-3 file:py-1.5 file:text-xs file:font-medium file:text-zinc-700 hover:file:bg-zinc-50"
                  />
                  <button
                    type="submit"
                    disabled={!videoFile}
                    className="mt-3 inline-flex w-full items-center justify-center gap-1.5 rounded-lg bg-indigo-600 px-3 py-2 text-xs font-semibold text-white transition hover:bg-indigo-700 disabled:opacity-40"
                  >
                    Upload &amp; Process Video
                  </button>
                </form>

                {bundle.jobs && bundle.jobs.length > 0 && (
                  <div className="space-y-2">
                    <h3 className="text-[11px] font-semibold uppercase tracking-wider text-zinc-500">Recent AI Jobs</h3>
                    {bundle.jobs.slice(0, 4).map((j) => (
                      <div key={j.id} className="rounded-lg border border-zinc-200 bg-white px-3 py-2 text-xs">
                        <div className="flex items-center justify-between">
                          <span className="font-medium text-zinc-700">{j.job_type}</span>
                          <span
                            className={`rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                              j.status === "READY_FOR_REVIEW"
                                ? "bg-emerald-50 text-emerald-700"
                                : j.status === "FAILED"
                                ? "bg-red-50 text-red-700"
                                : "bg-amber-50 text-amber-700"
                            }`}
                          >
                            {j.status}
                          </span>
                        </div>
                        {j.error_msg && <p className="mt-1 text-[11px] text-red-600">{j.error_msg}</p>}
                      </div>
                    ))}
                  </div>
                )}
              </div>
            )}

            {tab === "spots" && (
              <div className="space-y-4">
                {draftPin && (
                  <form onSubmit={handleCreateDraftSpot} className="rounded-xl border border-indigo-200 bg-indigo-50/50 p-3.5">
                    <div className="flex items-center justify-between">
                      <span className="text-xs font-semibold text-indigo-950">New Pin on {activeFloor?.label}</span>
                      <button type="button" onClick={() => setDraftPin(null)} className="text-zinc-400 hover:text-zinc-700">
                        <X className="h-3.5 w-3.5" />
                      </button>
                    </div>
                    <input
                      autoFocus
                      required
                      value={draftName}
                      onChange={(e) => setDraftName(e.target.value)}
                      placeholder="Spot name (e.g., Main Reception)"
                      className="mt-2.5 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs focus:border-indigo-600 focus:outline-none"
                    />
                    <select
                      value={draftCat}
                      onChange={(e) => setDraftCat(e.target.value)}
                      className="mt-2 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                    >
                      <option value="general">General</option>
                      <option value="entrance">Entrance</option>
                      <option value="dining">Dining</option>
                      <option value="retail">Retail</option>
                      <option value="service">Service</option>
                      <option value="restroom">Restroom</option>
                      <option value="landmark">Landmark</option>
                    </select>
                    <textarea
                      rows={2}
                      value={draftDetails}
                      onChange={(e) => setDraftDetails(e.target.value)}
                      placeholder="Details or walking notes..."
                      className="mt-2 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                    />
                    <label className="mt-2 flex items-center gap-1.5 text-xs text-zinc-700">
                      <input type="checkbox" checked={draftEntrance} onChange={(e) => setDraftEntrance(e.target.checked)} />
                      Mark as Main Entrance
                    </label>
                    <button
                      type="submit"
                      className="mt-2.5 w-full rounded-lg bg-indigo-600 py-1.5 text-xs font-semibold text-white hover:bg-indigo-700"
                    >
                      Save Pin
                    </button>
                  </form>
                )}

                {selectedSpot && (
                  <div className="rounded-xl border border-zinc-200 bg-zinc-50 p-3.5 text-xs">
                    <div className="flex items-center justify-between">
                      <span className="font-semibold text-zinc-900">Edit Selected Spot</span>
                      <button
                        onClick={async () => {
                          await api.deleteSpot(selectedSpot.id);
                          setSelectedSpotId(null);
                          load();
                        }}
                        className="font-medium text-red-600 hover:underline"
                      >
                        Delete
                      </button>
                    </div>
                    <input
                      value={selectedSpot.name}
                      onChange={(e) =>
                        setBundle((b) =>
                          b ? { ...b, spots: b.spots.map((s) => (s.id === selectedSpot.id ? { ...s, name: e.target.value } : s)) } : b
                        )
                      }
                      className="mt-2 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5"
                    />
                    <div className="mt-2 grid grid-cols-2 gap-2">
                      <select
                        value={selectedSpot.category}
                        onChange={(e) =>
                          setBundle((b) =>
                            b
                              ? { ...b, spots: b.spots.map((s) => (s.id === selectedSpot.id ? { ...s, category: e.target.value } : s)) }
                              : b
                          )
                        }
                        className="rounded-lg border border-zinc-300 bg-white px-2 py-1.5"
                      >
                        <option value="general">General</option>
                        <option value="entrance">Entrance</option>
                        <option value="dining">Dining</option>
                        <option value="retail">Retail</option>
                        <option value="restroom">Restroom</option>
                        <option value="service">Service</option>
                        <option value="landmark">Landmark</option>
                      </select>
                      <select
                        value={selectedSpot.floor_id || ""}
                        onChange={(e) =>
                          setBundle((b) =>
                            b
                              ? { ...b, spots: b.spots.map((s) => (s.id === selectedSpot.id ? { ...s, floor_id: e.target.value } : s)) }
                              : b
                          )
                        }
                        className="rounded-lg border border-zinc-300 bg-white px-2 py-1.5"
                      >
                        <option value="">Unassigned</option>
                        {floorsDesc.map((f) => (
                          <option key={f.id} value={f.id}>
                            {f.label}
                          </option>
                        ))}
                      </select>
                    </div>
                    <textarea
                      rows={2}
                      value={selectedSpot.details}
                      onChange={(e) =>
                        setBundle((b) =>
                          b ? { ...b, spots: b.spots.map((s) => (s.id === selectedSpot.id ? { ...s, details: e.target.value } : s)) } : b
                        )
                      }
                      placeholder="Details..."
                      className="mt-2 w-full rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5"
                    />
                    <label className="mt-2 flex items-center gap-1.5 text-zinc-700">
                      <input
                        type="checkbox"
                        checked={selectedSpot.is_entrance}
                        onChange={(e) =>
                          setBundle((b) =>
                            b
                              ? { ...b, spots: b.spots.map((s) => (s.id === selectedSpot.id ? { ...s, is_entrance: e.target.checked } : s)) }
                              : b
                          )
                        }
                      />
                      Main Entrance (starting point for directions)
                    </label>
                    <button
                      onClick={() => handleSaveSpot(selectedSpot)}
                      className="mt-2.5 w-full rounded-lg bg-zinc-900 py-1.5 font-semibold text-white hover:bg-zinc-800"
                    >
                      Save Changes
                    </button>
                  </div>
                )}

                <div className="space-y-2">
                  {bundle.spots.length === 0 ? (
                    <p className="py-6 text-center text-xs text-zinc-500">
                      Click anywhere on the map canvas to drop your first pin.
                    </p>
                  ) : (
                    bundle.spots.map((sp) => (
                      <button
                        key={sp.id}
                        type="button"
                        onClick={() => {
                          setSelectedSpotId(sp.id);
                          setDraftPin(null);
                          if (sp.floor_id) setActiveFloorId(sp.floor_id);
                        }}
                        className={`flex w-full items-center justify-between rounded-xl border p-3 text-left text-xs transition ${
                          selectedSpotId === sp.id
                            ? "border-indigo-600 bg-indigo-50/70"
                            : "border-zinc-200 bg-white hover:border-zinc-300"
                        }`}
                      >
                        <div className="min-w-0">
                          <div className="flex items-center gap-1.5 font-semibold text-zinc-900">
                            <MapPin className="h-3.5 w-3.5 shrink-0 text-zinc-400" />
                            <span className="truncate">{sp.name}</span>
                          </div>
                          <p className="mt-0.5 pl-5 text-[11px] text-zinc-500">
                            {floorsDesc.find((f) => f.id === sp.floor_id)?.label || sp.floor_hint || "Unassigned"} · {sp.category}
                          </p>
                        </div>
                        <span
                          className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium ${
                            sp.x_norm != null ? "bg-emerald-50 text-emerald-700" : "bg-amber-50 text-amber-700"
                          }`}
                        >
                          {sp.x_norm != null ? "Pinned" : "Place"}
                        </span>
                      </button>
                    ))
                  )}
                </div>
              </div>
            )}

            {tab === "connectors" && (
              <div className="space-y-4">
                <div className="rounded-xl border border-zinc-200 bg-zinc-50/50 p-4">
                  <h2 className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-zinc-700">
                    <Route className="h-3.5 w-3.5 text-indigo-600" /> Link Vertical Shafts
                  </h2>
                  <p className="mt-1 text-xs text-zinc-500">
                    Place an elevator or stairwell on two or more floors to enable cross-floor directions.
                  </p>
                  <div className="mt-3 grid grid-cols-2 gap-2">
                    <input
                      value={shaftCode}
                      onChange={(e) => setShaftCode(e.target.value)}
                      placeholder="ELEVATOR_A"
                      className="rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                    />
                    <select
                      value={connType}
                      onChange={(e) => setConnType(e.target.value as "elevator" | "stairs" | "escalator")}
                      className="rounded-lg border border-zinc-300 bg-white px-2.5 py-1.5 text-xs"
                    >
                      <option value="elevator">Elevator</option>
                      <option value="stairs">Stairs</option>
                      <option value="escalator">Escalator</option>
                    </select>
                  </div>
                  <div className="mt-3 flex gap-2">
                    <button
                      type="button"
                      onClick={() => setPlacingConnector((v) => !v)}
                      className={`flex-1 rounded-lg px-3 py-2 text-xs font-semibold transition ${
                        placingConnector
                          ? "bg-indigo-600 text-white"
                          : "border border-zinc-300 bg-white text-zinc-700 hover:bg-zinc-50"
                      }`}
                    >
                      <Plus className="mr-1 inline h-3.5 w-3.5" />
                      {placingConnector ? `Picking (${pendingConnNodes.length} floors)` : "Select Nodes on Map"}
                    </button>
                    {pendingConnNodes.length >= 2 && (
                      <button
                        type="button"
                        onClick={handleSaveConnector}
                        className="rounded-lg bg-zinc-900 px-3 py-2 text-xs font-semibold text-white hover:bg-zinc-800"
                      >
                        Save Link
                      </button>
                    )}
                  </div>
                </div>

                <div className="space-y-2">
                  {bundle.connectors.map((c) => (
                    <div
                      key={c.id}
                      className="flex items-center justify-between rounded-xl border border-zinc-200 bg-white px-3.5 py-2.5 text-xs"
                    >
                      <div>
                        <p className="font-semibold text-zinc-900">{c.shaft_code}</p>
                        <p className="text-[11px] capitalize text-zinc-500">
                          {c.connector_type} · {c.nodes.length} floors
                        </p>
                      </div>
                      <button
                        onClick={() => api.deleteConnector(c.id).then(load)}
                        className="rounded-lg p-1.5 text-zinc-400 hover:bg-red-50 hover:text-red-600"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        </aside>

        {/* Full-bleed Map Canvas */}
        <section className="relative min-h-[460px]">
          <FloorMapCanvas
            floor={activeFloor}
            spots={bundle.spots}
            connectors={bundle.connectors}
            selectedSpotId={selectedSpotId}
            draggablePins={true}
            onSelectSpot={(s) => {
              setSelectedSpotId(s.id);
              setDraftPin(null);
              setPlacingConnector(false);
              setTab("spots");
            }}
            onMoveSpot={handleMoveSpot}
            onMapClick={handleMapClick}
            clickHint={clickHint}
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
    </div>
  );
}
