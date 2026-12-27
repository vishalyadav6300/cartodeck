package models

// Venue represents a building or place containing one or more floors.
type Venue struct {
	ID          string   `json:"id"`
	Slug        string   `json:"slug"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Address     string   `json:"address"`
	Lat         *float64 `json:"lat,omitempty"`
	Lng         *float64 `json:"lng,omitempty"`
	Published   bool     `json:"published"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at"`
}

// Floor represents one level of a venue with its floorplan image.
type Floor struct {
	ID          string `json:"id"`
	VenueID     string `json:"venue_id"`
	LevelNumber int    `json:"level_number"`
	Label       string `json:"label"`
	ImageKey    string `json:"image_key"`
	ImageURL    string `json:"image_url,omitempty"`
	WidthPx     int    `json:"width_px"`
	HeightPx    int    `json:"height_px"`
	CreatedAt   string `json:"created_at"`
}

// Spot represents a point of interest on a floor (manual or AI-extracted).
type Spot struct {
	ID             string   `json:"id"`
	VenueID        string   `json:"venue_id"`
	FloorID        *string  `json:"floor_id,omitempty"`
	JobID          *string  `json:"job_id,omitempty"`
	Name           string   `json:"name"`
	Category       string   `json:"category"`
	Details        string   `json:"details"`
	SpatialClues   string   `json:"spatial_clues"`
	VisibleSignage string   `json:"visible_signage"`
	FloorHint      string   `json:"floor_hint"`
	XNorm          *float64 `json:"x_norm,omitempty"`
	YNorm          *float64 `json:"y_norm,omitempty"`
	VideoKey       string   `json:"video_key"`
	VideoURL       string   `json:"video_url,omitempty"`
	VideoStartSec  int      `json:"video_start_sec"`
	VideoEndSec    int      `json:"video_end_sec"`
	ThumbnailKey   string   `json:"thumbnail_key"`
	ThumbnailURL   string   `json:"thumbnail_url,omitempty"`
	IsEntrance     bool     `json:"is_entrance"`
	Verified       bool     `json:"verified"`
	CreatedAt      string   `json:"created_at"`
}

// ConnectorNode represents a point where a shaft (elevator/stairs) meets a floor.
type ConnectorNode struct {
	ID          string  `json:"id"`
	ConnectorID string  `json:"connector_id"`
	FloorID     string  `json:"floor_id"`
	XNorm       float64 `json:"x_norm"`
	YNorm       float64 `json:"y_norm"`
}

// Connector links multiple floors via an elevator, stairs, or escalator.
type Connector struct {
	ID            string          `json:"id"`
	VenueID       string          `json:"venue_id"`
	ShaftCode     string          `json:"shaft_code"`
	ConnectorType string          `json:"connector_type"`
	Nodes         []ConnectorNode `json:"nodes"`
}

// ProcessingJob tracks an async AI extraction task (image scan or video scan).
type ProcessingJob struct {
	ID          string  `json:"id"`
	VenueID     string  `json:"venue_id"`
	FloorID     *string `json:"floor_id,omitempty"`
	JobType     string  `json:"job_type"` // IMAGE_SCAN | VIDEO_SCAN
	InputKey    string  `json:"input_key"`
	Status      string  `json:"status"` // PENDING | PROCESSING | READY_FOR_REVIEW | FAILED
	DetectedGPS string  `json:"detected_gps,omitempty"`
	RawAIJSON   string  `json:"raw_ai_json,omitempty"`
	ErrorMsg    string  `json:"error_msg,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
}

// OutdoorLinks provides free and commercial map deep links for getting to the venue.
type OutdoorLinks struct {
	OSMURL        string `json:"osm_url,omitempty"`
	GoogleMapsURL string `json:"google_maps_url,omitempty"`
	AppleMapsURL  string `json:"apple_maps_url,omitempty"`
}

// VenueBundle aggregates full venue data for admin review, public viewing, or export.
type VenueBundle struct {
	Venue        Venue           `json:"venue"`
	Floors       []Floor         `json:"floors"`
	Spots        []Spot          `json:"spots"`
	Connectors   []Connector     `json:"connectors"`
	Jobs         []ProcessingJob `json:"jobs,omitempty"`
	OutdoorLinks OutdoorLinks    `json:"outdoor_links"`
}

// DirectionStep describes one leg of a cross-floor indoor path.
type DirectionStep struct {
	FloorID       string  `json:"floor_id"`
	FloorLabel    string  `json:"floor_label"`
	LevelNumber   int     `json:"level_number"`
	Instruction   string  `json:"instruction"`
	Action        string  `json:"action"` // start | walk | connector | arrive
	FromX         float64 `json:"from_x"`
	FromY         float64 `json:"from_y"`
	ToX           float64 `json:"to_x"`
	ToY           float64 `json:"to_y"`
	ConnectorType string  `json:"connector_type,omitempty"`
}
