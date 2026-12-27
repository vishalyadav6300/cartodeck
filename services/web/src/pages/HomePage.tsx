import { useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { ArrowRight, Building2, Compass, Download, ExternalLink, MapPin, Plus, Trash2 } from "lucide-react";
import { api } from "../api";
import type { Venue } from "../types";

export function HomePage() {
  const nav = useNavigate();
  const [venues, setVenues] = useState<Venue[]>([]);
  const [name, setName] = useState("");
  const [address, setAddress] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [error, setError] = useState("");

  async function refresh() {
    try {
      setVenues(await api.listVenues());
    } catch (e) {
      setError((e as Error).message);
    }
  }

  useEffect(() => {
    refresh();
  }, []);

  async function handleCreate(e: React.FormEvent) {
    e.preventDefault();
    if (!name.trim()) return;
    setBusy(true);
    setError("");
    try {
      const v = await api.createVenue({ name, address, description });
      nav(`/admin/venues/${v.id}`);
    } catch (err) {
      setError((err as Error).message);
    } finally {
      setBusy(false);
    }
  }

  async function handleDelete(id: string) {
    await api.deleteVenue(id);
    setConfirmDeleteId(null);
    refresh();
  }

  return (
    <div className="min-h-screen bg-zinc-50 text-zinc-900">
      <header className="border-b border-zinc-200/80 bg-white/90 backdrop-blur">
        <div className="mx-auto flex max-w-6xl items-center justify-between px-6 py-3.5">
          <div className="flex items-center gap-3">
            <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-zinc-900 text-white shadow-sm">
              <Compass className="h-4.5 w-4.5" />
            </div>
            <div>
              <h1 className="text-base font-bold tracking-tight text-zinc-950">CartoDeck</h1>
              <p className="text-xs text-zinc-500">Multi-Floor Indoor &amp; Video Wayfinding Studio</p>
            </div>
          </div>
          <div className="flex items-center gap-2 rounded-full border border-zinc-200 bg-zinc-50 px-3 py-1 text-xs font-medium text-zinc-600">
            <span className="h-1.5 w-1.5 rounded-full bg-emerald-500" />
            Self-Hosted Workspace
          </div>
        </div>
      </header>

      <main className="mx-auto grid max-w-6xl gap-10 px-6 py-10 lg:grid-cols-12">
        <section className="lg:col-span-5">
          <div className="rounded-2xl border border-zinc-200 bg-white p-6 shadow-sm">
            <div className="flex items-center gap-2 text-xs font-semibold uppercase tracking-wider text-indigo-600">
              <Plus className="h-3.5 w-3.5" /> New Space
            </div>
            <h2 className="mt-1.5 text-lg font-semibold tracking-tight text-zinc-950">Create a Place Map</h2>
            <p className="mt-1 text-sm leading-relaxed text-zinc-500">
              Upload floorplan images, a walkthrough video, or both to build a shareable multi-floor navigation map.
            </p>

            <form onSubmit={handleCreate} className="mt-6 space-y-4">
              <div>
                <label className="block text-xs font-medium text-zinc-700">Place or Building Name</label>
                <input
                  required
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                  placeholder="e.g., Central Innovation Campus"
                  className="mt-1.5 w-full rounded-xl border border-zinc-300 bg-white px-3.5 py-2.5 text-sm text-zinc-900 placeholder:text-zinc-400 focus:border-indigo-600 focus:outline-none focus:ring-2 focus:ring-indigo-600/10"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-700">
                  Street Address <span className="font-normal text-zinc-400">(optional, enables outdoor map links)</span>
                </label>
                <input
                  value={address}
                  onChange={(e) => setAddress(e.target.value)}
                  placeholder="e.g., 100 Market St, San Francisco"
                  className="mt-1.5 w-full rounded-xl border border-zinc-300 bg-white px-3.5 py-2.5 text-sm text-zinc-900 placeholder:text-zinc-400 focus:border-indigo-600 focus:outline-none focus:ring-2 focus:ring-indigo-600/10"
                />
              </div>
              <div>
                <label className="block text-xs font-medium text-zinc-700">
                  Visitor Summary <span className="font-normal text-zinc-400">(optional)</span>
                </label>
                <textarea
                  rows={2}
                  value={description}
                  onChange={(e) => setDescription(e.target.value)}
                  placeholder="Opening hours, parking entrance, or accessibility notes"
                  className="mt-1.5 w-full rounded-xl border border-zinc-300 bg-white px-3.5 py-2.5 text-sm text-zinc-900 placeholder:text-zinc-400 focus:border-indigo-600 focus:outline-none focus:ring-2 focus:ring-indigo-600/10"
                />
              </div>
              {error && <p className="rounded-lg bg-red-50 px-3 py-2 text-xs font-medium text-red-700">{error}</p>}
              <button
                type="submit"
                disabled={busy}
                className="inline-flex w-full items-center justify-center gap-2 rounded-xl bg-zinc-900 px-4 py-2.5 text-sm font-semibold text-white shadow-sm transition hover:bg-zinc-800 disabled:opacity-60"
              >
                {busy ? "Creating..." : "Continue to Map Studio"}
                <ArrowRight className="h-4 w-4" />
              </button>
            </form>
          </div>
        </section>

        <section className="lg:col-span-7">
          <div className="mb-4 flex items-center justify-between">
            <h2 className="text-sm font-semibold uppercase tracking-wider text-zinc-500">
              Your Spaces ({venues.length})
            </h2>
          </div>

          {venues.length === 0 ? (
            <div className="flex flex-col items-center justify-center rounded-2xl border border-dashed border-zinc-300 bg-white/70 p-14 text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-2xl bg-zinc-100 text-zinc-500">
                <Building2 className="h-6 w-6" />
              </div>
              <p className="mt-4 text-sm font-semibold text-zinc-900">No maps created yet</p>
              <p className="mt-1 max-w-xs text-xs leading-relaxed text-zinc-500">
                Create your first space on the left to upload floorplan images or a walkthrough video.
              </p>
            </div>
          ) : (
            <div className="space-y-3">
              {venues.map((v) => (
                <div
                  key={v.id}
                  className="group flex flex-wrap items-center justify-between gap-4 rounded-2xl border border-zinc-200 bg-white p-4 shadow-sm transition hover:border-zinc-300"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex items-center gap-2.5">
                      <MapPin className="h-4 w-4 shrink-0 text-zinc-400" />
                      <h3 className="truncate text-sm font-semibold text-zinc-950">{v.name}</h3>
                      <span
                        className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium ${
                          v.published
                            ? "bg-emerald-50 text-emerald-700 ring-1 ring-inset ring-emerald-200"
                            : "bg-zinc-100 text-zinc-600 ring-1 ring-inset ring-zinc-200"
                        }`}
                      >
                        {v.published ? "Published" : "Draft"}
                      </span>
                    </div>
                    <p className="mt-1 truncate pl-6 text-xs text-zinc-500">
                      {v.address || v.description || `/v/${v.slug}`}
                    </p>
                  </div>

                  <div className="flex items-center gap-2">
                    <Link
                      to={`/admin/venues/${v.id}`}
                      className="rounded-lg border border-zinc-200 bg-white px-3 py-1.5 text-xs font-medium text-zinc-700 transition hover:bg-zinc-50"
                    >
                      Studio
                    </Link>
                    {v.published && (
                      <Link
                        to={`/v/${v.slug}`}
                        className="inline-flex items-center gap-1 rounded-lg bg-zinc-900 px-3 py-1.5 text-xs font-medium text-white transition hover:bg-zinc-800"
                      >
                        Open Map <ExternalLink className="h-3 w-3" />
                      </Link>
                    )}
                    <a
                      href={api.exportUrl(v.id)}
                      className="inline-flex items-center gap-1 rounded-lg border border-zinc-200 bg-zinc-50 px-2.5 py-1.5 text-xs font-medium text-zinc-700 transition hover:bg-zinc-100"
                      title="Download self-contained static HTML/JS app (.zip)"
                    >
                      <Download className="h-3.5 w-3.5" /> .zip
                    </a>
                    {confirmDeleteId === v.id ? (
                      <div className="flex items-center gap-1">
                        <button
                          onClick={() => handleDelete(v.id)}
                          className="rounded-lg bg-red-600 px-2.5 py-1.5 text-xs font-medium text-white hover:bg-red-700"
                        >
                          Confirm
                        </button>
                        <button
                          onClick={() => setConfirmDeleteId(null)}
                          className="rounded-lg px-2 py-1.5 text-xs font-medium text-zinc-500 hover:bg-zinc-100"
                        >
                          Cancel
                        </button>
                      </div>
                    ) : (
                      <button
                        onClick={() => setConfirmDeleteId(v.id)}
                        className="rounded-lg p-1.5 text-zinc-400 transition hover:bg-red-50 hover:text-red-600"
                        title="Delete space"
                      >
                        <Trash2 className="h-4 w-4" />
                      </button>
                    )}
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </main>
    </div>
  );
}
