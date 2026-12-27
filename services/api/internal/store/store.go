package store

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/cartodeck/cartodeck/services/api/internal/models"
	_ "modernc.org/sqlite"
)

//go:embed sql/*.sql
var migrationFS embed.FS

// Store manages persistence across SQLite (laptop mode) and PostgreSQL (scale mode).
type Store struct {
	db     *sql.DB
	driver string
}

// Open initializes the database connection and runs schema migrations.
func Open(driver, dsn string) (*Store, error) {
	var sqlDriver string
	switch driver {
	case "sqlite":
		sqlDriver = "sqlite"
		if dsn != ":memory:" && !strings.HasPrefix(dsn, "file:") {
			if err := os.MkdirAll(filepath.Dir(dsn), 0o755); err != nil {
				return nil, fmt.Errorf("mkdir sqlite dir: %w", err)
			}
		}
	case "postgres", "postgresql":
		driver = "postgres"
		sqlDriver = "pgx"
	default:
		return nil, fmt.Errorf("unsupported DB_DRIVER %q", driver)
	}

	db, err := sql.Open(sqlDriver, dsn)
	if err != nil {
		return nil, err
	}
	if driver == "sqlite" {
		// Single-writer lock discipline avoids SQLITE_BUSY under concurrent API + worker calls.
		db.SetMaxOpenConns(1)
		for _, pragma := range []string{
			"PRAGMA foreign_keys = ON;",
			"PRAGMA journal_mode = WAL;",
			"PRAGMA busy_timeout = 5000;",
		} {
			if _, err := db.Exec(pragma); err != nil {
				db.Close()
				return nil, fmt.Errorf("sqlite pragma %q: %w", pragma, err)
			}
		}
	}

	s := &Store{db: db, driver: driver}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

func (s *Store) migrate() error {
	file := "sql/sqlite_init.sql"
	if s.driver == "postgres" {
		file = "sql/postgres_init.sql"
	}
	raw, err := migrationFS.ReadFile(file)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(string(raw))
	return err
}

func (s *Store) q(query string) string {
	if s.driver != "postgres" {
		return query
	}
	var out strings.Builder
	idx := 1
	for i := 0; i < len(query); i++ {
		if query[i] == '?' {
			fmt.Fprintf(&out, "$%d", idx)
			idx++
		} else {
			out.WriteByte(query[i])
		}
	}
	return out.String()
}

func nowUTC() string {
	return time.Now().UTC().Format(time.RFC3339)
}

// CreateVenue persists a new venue.
func (s *Store) CreateVenue(ctx context.Context, v models.Venue) (models.Venue, error) {
	if v.ID == "" {
		v.ID = uuid.NewString()
	}
	now := nowUTC()
	v.CreatedAt = now
	v.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO venues (id, slug, name, description, address, lat, lng, published, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), v.ID, v.Slug, v.Name, v.Description, v.Address, v.Lat, v.Lng, v.Published, v.CreatedAt, v.UpdatedAt)
	return v, err
}

// ListVenues returns all venues ordered by most recently created.
func (s *Store) ListVenues(ctx context.Context) ([]models.Venue, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT id, slug, name, description, address, lat, lng, published,
		       CAST(created_at AS TEXT), CAST(updated_at AS TEXT)
		FROM venues ORDER BY created_at DESC
	`))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Venue{}
	for rows.Next() {
		var v models.Venue
		if err := rows.Scan(&v.ID, &v.Slug, &v.Name, &v.Description, &v.Address, &v.Lat, &v.Lng, &v.Published, &v.CreatedAt, &v.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (s *Store) getVenue(ctx context.Context, column, val string) (models.Venue, error) {
	var v models.Venue
	row := s.db.QueryRowContext(ctx, s.q(fmt.Sprintf(`
		SELECT id, slug, name, description, address, lat, lng, published,
		       CAST(created_at AS TEXT), CAST(updated_at AS TEXT)
		FROM venues WHERE %s = ?
	`, column)), val)
	err := row.Scan(&v.ID, &v.Slug, &v.Name, &v.Description, &v.Address, &v.Lat, &v.Lng, &v.Published, &v.CreatedAt, &v.UpdatedAt)
	return v, err
}

func (s *Store) GetVenueByID(ctx context.Context, id string) (models.Venue, error) {
	return s.getVenue(ctx, "id", id)
}

func (s *Store) GetVenueBySlug(ctx context.Context, slug string) (models.Venue, error) {
	return s.getVenue(ctx, "slug", slug)
}

func (s *Store) PublishVenue(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, s.q(`
		UPDATE venues SET published = ?, updated_at = ? WHERE id = ?
	`), true, nowUTC(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	return nil
}

func (s *Store) DeleteVenue(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM venues WHERE id = ?`), id)
	return err
}

// CreateFloor inserts or replaces a floor level for a venue.
func (s *Store) CreateFloor(ctx context.Context, f models.Floor) (models.Floor, error) {
	if f.ID == "" {
		f.ID = uuid.NewString()
	}
	f.CreatedAt = nowUTC()
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO floors (id, venue_id, level_number, label, image_key, width_px, height_px, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`), f.ID, f.VenueID, f.LevelNumber, f.Label, f.ImageKey, f.WidthPx, f.HeightPx, f.CreatedAt)
	return f, err
}

func (s *Store) ListFloors(ctx context.Context, venueID string) ([]models.Floor, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT id, venue_id, level_number, label, image_key, width_px, height_px, CAST(created_at AS TEXT)
		FROM floors WHERE venue_id = ? ORDER BY level_number ASC
	`), venueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Floor{}
	for rows.Next() {
		var f models.Floor
		if err := rows.Scan(&f.ID, &f.VenueID, &f.LevelNumber, &f.Label, &f.ImageKey, &f.WidthPx, &f.HeightPx, &f.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (s *Store) DeleteFloor(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM floors WHERE id = ?`), id)
	return err
}

// CreateSpot saves a spot (manual or AI-detected).
func (s *Store) CreateSpot(ctx context.Context, sp models.Spot) (models.Spot, error) {
	if sp.ID == "" {
		sp.ID = uuid.NewString()
	}
	if sp.Category == "" {
		sp.Category = "general"
	}
	sp.CreatedAt = nowUTC()
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO spots (
			id, venue_id, floor_id, job_id, name, category, details, spatial_clues,
			visible_signage, floor_hint, x_norm, y_norm, video_key, video_start_sec,
			video_end_sec, thumbnail_key, is_entrance, verified, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), sp.ID, sp.VenueID, sp.FloorID, sp.JobID, sp.Name, sp.Category, sp.Details, sp.SpatialClues,
		sp.VisibleSignage, sp.FloorHint, sp.XNorm, sp.YNorm, sp.VideoKey, sp.VideoStartSec,
		sp.VideoEndSec, sp.ThumbnailKey, sp.IsEntrance, sp.Verified, sp.CreatedAt)
	return sp, err
}

// SpotPatch carries partial updates for an existing spot.
type SpotPatch struct {
	FloorID    *string  `json:"floor_id"`
	Name       *string  `json:"name"`
	Category   *string  `json:"category"`
	Details    *string  `json:"details"`
	XNorm      *float64 `json:"x_norm"`
	YNorm      *float64 `json:"y_norm"`
	IsEntrance *bool    `json:"is_entrance"`
	Verified   *bool    `json:"verified"`
}

func (s *Store) GetSpot(ctx context.Context, id string) (models.Spot, error) {
	var sp models.Spot
	row := s.db.QueryRowContext(ctx, s.q(`
		SELECT id, venue_id, floor_id, job_id, name, category, details, spatial_clues,
		       visible_signage, floor_hint, x_norm, y_norm, video_key, video_start_sec,
		       video_end_sec, thumbnail_key, is_entrance, verified, CAST(created_at AS TEXT)
		FROM spots WHERE id = ?
	`), id)
	err := row.Scan(&sp.ID, &sp.VenueID, &sp.FloorID, &sp.JobID, &sp.Name, &sp.Category, &sp.Details,
		&sp.SpatialClues, &sp.VisibleSignage, &sp.FloorHint, &sp.XNorm, &sp.YNorm, &sp.VideoKey,
		&sp.VideoStartSec, &sp.VideoEndSec, &sp.ThumbnailKey, &sp.IsEntrance, &sp.Verified, &sp.CreatedAt)
	return sp, err
}

func (s *Store) UpdateSpot(ctx context.Context, id string, p SpotPatch) (models.Spot, error) {
	cur, err := s.GetSpot(ctx, id)
	if err != nil {
		return cur, err
	}
	if p.FloorID != nil {
		cur.FloorID = p.FloorID
	}
	if p.Name != nil {
		cur.Name = *p.Name
	}
	if p.Category != nil {
		cur.Category = *p.Category
	}
	if p.Details != nil {
		cur.Details = *p.Details
	}
	if p.XNorm != nil {
		cur.XNorm = p.XNorm
	}
	if p.YNorm != nil {
		cur.YNorm = p.YNorm
	}
	if p.IsEntrance != nil {
		cur.IsEntrance = *p.IsEntrance
	}
	if p.Verified != nil {
		cur.Verified = *p.Verified
	}
	_, err = s.db.ExecContext(ctx, s.q(`
		UPDATE spots
		SET floor_id = ?, name = ?, category = ?, details = ?, x_norm = ?, y_norm = ?, is_entrance = ?, verified = ?
		WHERE id = ?
	`), cur.FloorID, cur.Name, cur.Category, cur.Details, cur.XNorm, cur.YNorm, cur.IsEntrance, cur.Verified, id)
	return cur, err
}

func (s *Store) ListSpots(ctx context.Context, venueID string) ([]models.Spot, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT id, venue_id, floor_id, job_id, name, category, details, spatial_clues,
		       visible_signage, floor_hint, x_norm, y_norm, video_key, video_start_sec,
		       video_end_sec, thumbnail_key, is_entrance, verified, CAST(created_at AS TEXT)
		FROM spots WHERE venue_id = ? ORDER BY video_start_sec ASC, created_at ASC
	`), venueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Spot{}
	for rows.Next() {
		var sp models.Spot
		if err := rows.Scan(&sp.ID, &sp.VenueID, &sp.FloorID, &sp.JobID, &sp.Name, &sp.Category, &sp.Details,
			&sp.SpatialClues, &sp.VisibleSignage, &sp.FloorHint, &sp.XNorm, &sp.YNorm, &sp.VideoKey,
			&sp.VideoStartSec, &sp.VideoEndSec, &sp.ThumbnailKey, &sp.IsEntrance, &sp.Verified, &sp.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSpot(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM spots WHERE id = ?`), id)
	return err
}

// CreateConnector creates a multi-floor connector (stairs/elevator/escalator) with its floor nodes.
func (s *Store) CreateConnector(ctx context.Context, c models.Connector) (models.Connector, error) {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, s.q(`
		INSERT INTO connectors (id, venue_id, shaft_code, connector_type) VALUES (?, ?, ?, ?)
	`), c.ID, c.VenueID, c.ShaftCode, c.ConnectorType); err != nil {
		return c, err
	}

	for i := range c.Nodes {
		if c.Nodes[i].ID == "" {
			c.Nodes[i].ID = uuid.NewString()
		}
		c.Nodes[i].ConnectorID = c.ID
		if _, err := tx.ExecContext(ctx, s.q(`
			INSERT INTO connector_nodes (id, connector_id, floor_id, x_norm, y_norm) VALUES (?, ?, ?, ?, ?)
		`), c.Nodes[i].ID, c.ID, c.Nodes[i].FloorID, c.Nodes[i].XNorm, c.Nodes[i].YNorm); err != nil {
			return c, err
		}
	}
	if err := tx.Commit(); err != nil {
		return c, err
	}
	return c, nil
}

func (s *Store) ListConnectors(ctx context.Context, venueID string) ([]models.Connector, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT id, venue_id, shaft_code, connector_type FROM connectors WHERE venue_id = ?
	`), venueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.Connector{}
	index := map[string]int{}
	for rows.Next() {
		var c models.Connector
		if err := rows.Scan(&c.ID, &c.VenueID, &c.ShaftCode, &c.ConnectorType); err != nil {
			return nil, err
		}
		c.Nodes = []models.ConnectorNode{}
		index[c.ID] = len(out)
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return out, nil
	}

	nodeRows, err := s.db.QueryContext(ctx, s.q(`
		SELECT cn.id, cn.connector_id, cn.floor_id, cn.x_norm, cn.y_norm
		FROM connector_nodes cn
		JOIN connectors c ON c.id = cn.connector_id
		WHERE c.venue_id = ?
	`), venueID)
	if err != nil {
		return nil, err
	}
	defer nodeRows.Close()
	for nodeRows.Next() {
		var n models.ConnectorNode
		if err := nodeRows.Scan(&n.ID, &n.ConnectorID, &n.FloorID, &n.XNorm, &n.YNorm); err != nil {
			return nil, err
		}
		if idx, ok := index[n.ConnectorID]; ok {
			out[idx].Nodes = append(out[idx].Nodes, n)
		}
	}
	return out, nodeRows.Err()
}

func (s *Store) DeleteConnector(ctx context.Context, id string) error {
	_, err := s.db.ExecContext(ctx, s.q(`DELETE FROM connectors WHERE id = ?`), id)
	return err
}

// CreateJob enqueues an AI extraction job in PENDING status.
func (s *Store) CreateJob(ctx context.Context, j models.ProcessingJob) (models.ProcessingJob, error) {
	if j.ID == "" {
		j.ID = uuid.NewString()
	}
	if j.Status == "" {
		j.Status = "PENDING"
	}
	now := nowUTC()
	j.CreatedAt = now
	j.UpdatedAt = now
	_, err := s.db.ExecContext(ctx, s.q(`
		INSERT INTO processing_jobs (id, venue_id, floor_id, job_type, input_key, status, detected_gps, raw_ai_json, error_msg, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`), j.ID, j.VenueID, j.FloorID, j.JobType, j.InputKey, j.Status, j.DetectedGPS, j.RawAIJSON, j.ErrorMsg, j.CreatedAt, j.UpdatedAt)
	return j, err
}

func (s *Store) GetJob(ctx context.Context, id string) (models.ProcessingJob, error) {
	var j models.ProcessingJob
	row := s.db.QueryRowContext(ctx, s.q(`
		SELECT id, venue_id, floor_id, job_type, input_key, status, detected_gps, raw_ai_json, error_msg,
		       CAST(created_at AS TEXT), CAST(updated_at AS TEXT)
		FROM processing_jobs WHERE id = ?
	`), id)
	err := row.Scan(&j.ID, &j.VenueID, &j.FloorID, &j.JobType, &j.InputKey, &j.Status, &j.DetectedGPS, &j.RawAIJSON, &j.ErrorMsg, &j.CreatedAt, &j.UpdatedAt)
	return j, err
}

func (s *Store) ListJobs(ctx context.Context, venueID string) ([]models.ProcessingJob, error) {
	rows, err := s.db.QueryContext(ctx, s.q(`
		SELECT id, venue_id, floor_id, job_type, input_key, status, detected_gps, raw_ai_json, error_msg,
		       CAST(created_at AS TEXT), CAST(updated_at AS TEXT)
		FROM processing_jobs WHERE venue_id = ? ORDER BY created_at DESC
	`), venueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []models.ProcessingJob{}
	for rows.Next() {
		var j models.ProcessingJob
		if err := rows.Scan(&j.ID, &j.VenueID, &j.FloorID, &j.JobType, &j.InputKey, &j.Status, &j.DetectedGPS, &j.RawAIJSON, &j.ErrorMsg, &j.CreatedAt, &j.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, j)
	}
	return out, rows.Err()
}

// ClaimNextJob atomically transitions the oldest PENDING job to PROCESSING.
func (s *Store) ClaimNextJob(ctx context.Context) (*models.ProcessingJob, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var j models.ProcessingJob
	row := tx.QueryRowContext(ctx, s.q(`
		SELECT id, venue_id, floor_id, job_type, input_key, status, detected_gps, raw_ai_json, error_msg,
		       CAST(created_at AS TEXT), CAST(updated_at AS TEXT)
		FROM processing_jobs WHERE status = 'PENDING' ORDER BY created_at ASC LIMIT 1
	`))
	if err := row.Scan(&j.ID, &j.VenueID, &j.FloorID, &j.JobType, &j.InputKey, &j.Status, &j.DetectedGPS, &j.RawAIJSON, &j.ErrorMsg, &j.CreatedAt, &j.UpdatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}

	now := nowUTC()
	res, err := tx.ExecContext(ctx, s.q(`
		UPDATE processing_jobs SET status = 'PROCESSING', updated_at = ? WHERE id = ? AND status = 'PENDING'
	`), now, j.ID)
	if err != nil {
		return nil, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil, nil
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	j.Status = "PROCESSING"
	j.UpdatedAt = now
	return &j, nil
}

// CompleteJob saves extracted draft spots and marks the job READY_FOR_REVIEW.
func (s *Store) CompleteJob(ctx context.Context, jobID, detectedGPS, rawAIJSON string, draftSpots []models.Spot) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	now := nowUTC()
	if _, err := tx.ExecContext(ctx, s.q(`
		UPDATE processing_jobs
		SET status = 'READY_FOR_REVIEW', detected_gps = ?, raw_ai_json = ?, error_msg = '', updated_at = ?
		WHERE id = ?
	`), detectedGPS, rawAIJSON, now, jobID); err != nil {
		return err
	}

	for _, sp := range draftSpots {
		if sp.ID == "" {
			sp.ID = uuid.NewString()
		}
		if sp.Category == "" {
			sp.Category = "general"
		}
		sp.CreatedAt = now
		if _, err := tx.ExecContext(ctx, s.q(`
			INSERT INTO spots (
				id, venue_id, floor_id, job_id, name, category, details, spatial_clues,
				visible_signage, floor_hint, x_norm, y_norm, video_key, video_start_sec,
				video_end_sec, thumbnail_key, is_entrance, verified, created_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`), sp.ID, sp.VenueID, sp.FloorID, sp.JobID, sp.Name, sp.Category, sp.Details, sp.SpatialClues,
			sp.VisibleSignage, sp.FloorHint, sp.XNorm, sp.YNorm, sp.VideoKey, sp.VideoStartSec,
			sp.VideoEndSec, sp.ThumbnailKey, sp.IsEntrance, sp.Verified, sp.CreatedAt); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *Store) FailJob(ctx context.Context, jobID, errMsg string) error {
	_, err := s.db.ExecContext(ctx, s.q(`
		UPDATE processing_jobs SET status = 'FAILED', error_msg = ?, updated_at = ? WHERE id = ?
	`), errMsg, nowUTC(), jobID)
	return err
}
