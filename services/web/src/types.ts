export interface Venue {
  id: string;
  slug: string;
  name: string;
  description: string;
  address: string;
  lat?: number;
  lng?: number;
  published: boolean;
  created_at: string;
  updated_at: string;
}

export interface Floor {
  id: string;
  venue_id: string;
  level_number: number;
  label: string;
  image_key: string;
  image_url?: string;
  width_px: number;
  height_px: number;
  created_at: string;
}

export interface Spot {
  id: string;
  venue_id: string;
  floor_id?: string | null;
  job_id?: string | null;
  name: string;
  category: string;
  details: string;
  spatial_clues: string;
  visible_signage: string;
  floor_hint: string;
  x_norm?: number | null;
  y_norm?: number | null;
  video_key: string;
  video_url?: string;
  video_start_sec: number;
  video_end_sec: number;
  thumbnail_key: string;
  thumbnail_url?: string;
  is_entrance: boolean;
  verified: boolean;
  created_at: string;
}

export interface ConnectorNode {
  id?: string;
  connector_id?: string;
  floor_id: string;
  x_norm: number;
  y_norm: number;
}

export interface Connector {
  id: string;
  venue_id: string;
  shaft_code: string;
  connector_type: "elevator" | "stairs" | "escalator";
  nodes: ConnectorNode[];
}

export interface ProcessingJob {
  id: string;
  venue_id: string;
  floor_id?: string | null;
  job_type: "IMAGE_SCAN" | "VIDEO_SCAN";
  input_key: string;
  status: "PENDING" | "PROCESSING" | "READY_FOR_REVIEW" | "FAILED";
  error_msg?: string;
  created_at: string;
  updated_at: string;
}

export interface OutdoorLinks {
  osm_url?: string;
  google_maps_url?: string;
  apple_maps_url?: string;
}

export interface VenueBundle {
  venue: Venue;
  floors: Floor[];
  spots: Spot[];
  connectors: Connector[];
  jobs?: ProcessingJob[];
  outdoor_links: OutdoorLinks;
}

export interface DirectionStep {
  floor_id: string;
  floor_label: string;
  level_number: number;
  instruction: string;
  action: "start" | "walk" | "connector" | "arrive";
  from_x: number;
  from_y: number;
  to_x: number;
  to_y: number;
  connector_type?: string;
}
