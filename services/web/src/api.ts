import type { Connector, DirectionStep, Floor, ProcessingJob, Spot, Venue, VenueBundle } from "./types";

async function req<T>(url: string, init?: RequestInit): Promise<T> {
  const res = await fetch(url, init);
  if (!res.ok) {
    const errBody = await res.json().catch(() => ({}));
    throw new Error(errBody.error || `Request failed (${res.status})`);
  }
  if (res.status === 204) return undefined as T;
  return res.json();
}

export const api = {
  listVenues: () => req<Venue[]>("/api/venues"),

  createVenue: (payload: { name: string; address: string; description: string }) =>
    req<Venue>("/api/venues", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    }),

  getVenue: (id: string) => req<VenueBundle>(`/api/venues/${id}`),

  deleteVenue: (id: string) => req<void>(`/api/venues/${id}`, { method: "DELETE" }),

  uploadFloor: (venueId: string, levelNumber: number, label: string, file: File, autoScan: boolean) => {
    const fd = new FormData();
    fd.append("level_number", String(levelNumber));
    fd.append("label", label);
    fd.append("auto_scan", autoScan ? "true" : "false");
    fd.append("file", file);
    return req<{ floor: Floor; job?: ProcessingJob }>(`/api/venues/${venueId}/floors`, {
      method: "POST",
      body: fd,
    });
  },

  deleteFloor: (floorId: string) => req<void>(`/api/floors/${floorId}`, { method: "DELETE" }),

  uploadVideo: (venueId: string, file: File, floorId?: string) => {
    const fd = new FormData();
    fd.append("file", file);
    if (floorId) fd.append("floor_id", floorId);
    return req<{ video_key: string; video_url: string; job: ProcessingJob }>(`/api/venues/${venueId}/video`, {
      method: "POST",
      body: fd,
    });
  },

  enqueueJob: (venueId: string, payload: { floor_id?: string; job_type: "IMAGE_SCAN" | "VIDEO_SCAN"; input_key: string }) =>
    req<ProcessingJob>(`/api/venues/${venueId}/jobs`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    }),

  createSpot: (venueId: string, spot: Partial<Spot>) =>
    req<Spot>(`/api/venues/${venueId}/spots`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(spot),
    }),

  updateSpot: (spotId: string, patch: Partial<Spot>) =>
    req<Spot>(`/api/spots/${spotId}`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(patch),
    }),

  deleteSpot: (spotId: string) => req<void>(`/api/spots/${spotId}`, { method: "DELETE" }),

  createConnector: (
    venueId: string,
    payload: { shaft_code: string; connector_type: "elevator" | "stairs" | "escalator"; nodes: { floor_id: string; x_norm: number; y_norm: number }[] }
  ) =>
    req<Connector>(`/api/venues/${venueId}/connectors`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    }),

  deleteConnector: (connectorId: string) => req<void>(`/api/connectors/${connectorId}`, { method: "DELETE" }),

  publishVenue: (venueId: string) =>
    req<{ published: boolean; slug: string; share_path: string; share_url: string }>(`/api/venues/${venueId}/publish`, {
      method: "POST",
    }),

  exportUrl: (venueId: string) => `/api/venues/${venueId}/export`,

  getPublicVenue: (slug: string) => req<VenueBundle>(`/api/public/v/${slug}`),

  getDirections: (slug: string, toSpotId: string, fromSpotId?: string, accessible?: boolean) => {
    const qs = new URLSearchParams({ to_spot: toSpotId });
    if (fromSpotId) qs.set("from_spot", fromSpotId);
    if (accessible) qs.set("accessible", "true");
    return req<{ from_spot: Spot; to_spot: Spot; steps: DirectionStep[] }>(`/api/public/v/${slug}/directions?${qs}`);
  },
};
