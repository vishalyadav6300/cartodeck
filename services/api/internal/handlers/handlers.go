package handlers

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/cartodeck/cartodeck/services/api/internal/blob"
	"github.com/cartodeck/cartodeck/services/api/internal/config"
	"github.com/cartodeck/cartodeck/services/api/internal/exporter"
	"github.com/cartodeck/cartodeck/services/api/internal/geocode"
	"github.com/cartodeck/cartodeck/services/api/internal/models"
	"github.com/cartodeck/cartodeck/services/api/internal/routing"
	"github.com/cartodeck/cartodeck/services/api/internal/store"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	_ "golang.org/x/image/webp"
)

var (
	nonAlnum = regexp.MustCompile(`[^a-z0-9]+`)
)

// Server wires HTTP endpoints to Store, BlobStore, and metrics.
type Server struct {
	cfg           config.Config
	store         *store.Store
	blobs         blob.Store
	webFS         fs.FS
	reqCounter    *prometheus.CounterVec
	jobsEnqueued  prometheus.Counter
	jobsCompleted prometheus.Counter
}

// NewServer constructs a configured API server and registers Prometheus collectors.
func NewServer(cfg config.Config, st *store.Store, bl blob.Store, webFS fs.FS, reg prometheus.Registerer) *Server {
	reqCounter := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "cartodeck_http_requests_total",
		Help: "Total HTTP requests processed by route and status.",
	}, []string{"method", "status"})
	jobsEnqueued := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "cartodeck_jobs_enqueued_total",
		Help: "Total AI extraction jobs enqueued.",
	})
	jobsCompleted := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "cartodeck_jobs_completed_total",
		Help: "Total AI extraction jobs completed.",
	})
	if reg != nil {
		reg.MustRegister(reqCounter, jobsEnqueued, jobsCompleted)
	}
	return &Server{
		cfg:           cfg,
		store:         st,
		blobs:         bl,
		webFS:         webFS,
		reqCounter:    reqCounter,
		jobsEnqueued:  jobsEnqueued,
		jobsCompleted: jobsCompleted,
	}
}

// Router returns the configured HTTP handler tree.
func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(s.corsMiddleware)
	r.Use(s.metricsMiddleware)

	r.Get("/healthz", s.healthz)
	r.Handle("/metrics", promhttp.Handler())
	r.Get("/media/*", s.serveMedia)

	r.Route("/api", func(r chi.Router) {
		r.Post("/venues", s.createVenue)
		r.Get("/venues", s.listVenues)
		r.Get("/venues/{id}", s.getVenue)
		r.Delete("/venues/{id}", s.deleteVenue)

		r.Post("/venues/{id}/floors", s.uploadFloor)
		r.Delete("/floors/{id}", s.deleteFloor)

		r.Post("/venues/{id}/video", s.uploadVideo)
		r.Post("/venues/{id}/jobs", s.enqueueJob)
		r.Get("/jobs/{id}", s.getJob)

		r.Post("/venues/{id}/spots", s.createSpot)
		r.Patch("/spots/{id}", s.updateSpot)
		r.Delete("/spots/{id}", s.deleteSpot)

		r.Post("/venues/{id}/connectors", s.createConnector)
		r.Delete("/connectors/{id}", s.deleteConnector)

		r.Post("/venues/{id}/publish", s.publishVenue)
		r.Get("/venues/{id}/export", s.exportVenueZip)

		// Public read-only endpoints
		r.Get("/public/v/{slug}", s.getPublicVenue)
		r.Get("/public/v/{slug}/directions", s.getPublicDirections)

		// Internal worker endpoints
		r.Post("/internal/jobs/claim", s.claimNextJob)
		r.Post("/internal/jobs/{id}/complete", s.completeJob)
		r.Post("/internal/jobs/{id}/fail", s.failJob)
		r.Post("/internal/blobs", s.uploadInternalBlob)
	})

	if s.webFS != nil {
		r.Get("/*", s.serveSPA)
	}
	return r
}

func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) metricsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		s.reqCounter.WithLabelValues(r.Method, strconv.Itoa(status)).Inc()
	})
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Ping(r.Context()); err != nil {
		writeErr(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) serveMedia(w http.ResponseWriter, r *http.Request) {
	key := strings.TrimPrefix(r.URL.Path, "/media/")
	if key == "" {
		http.NotFound(w, r)
		return
	}
	rc, size, err := s.blobs.Get(key)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer rc.Close()

	if ctype := mime.TypeByExtension(filepath.Ext(key)); ctype != "" {
		w.Header().Set("Content-Type", ctype)
	}
	if rs, ok := rc.(io.ReadSeeker); ok {
		http.ServeContent(w, r, path.Base(key), time.Time{}, rs)
		return
	}
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	_, _ = io.Copy(w, rc)
}

func (s *Server) serveSPA(w http.ResponseWriter, r *http.Request) {
	clean := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if clean == "" || clean == "." {
		clean = "index.html"
	}
	if f, err := s.webFS.Open(clean); err == nil {
		stat, _ := f.Stat()
		f.Close()
		if stat != nil && !stat.IsDir() {
			http.FileServer(http.FS(s.webFS)).ServeHTTP(w, r)
			return
		}
	}
	indexBytes, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(indexBytes)
}

func (s *Server) createVenue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		Address     string   `json:"address"`
		Lat         *float64 `json:"lat"`
		Lng         *float64 `json:"lng"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json payload")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeErr(w, http.StatusBadRequest, "venue name is required")
		return
	}

	if req.Lat == nil && req.Lng == nil && req.Address != "" && s.cfg.EnableGeocode {
		req.Lat, req.Lng = geocode.LookupAddress(r.Context(), req.Address)
	}

	slug := slugify(req.Name) + "-" + uuid.NewString()[:6]
	v, err := s.store.CreateVenue(r.Context(), models.Venue{
		Slug:        slug,
		Name:        req.Name,
		Description: req.Description,
		Address:     req.Address,
		Lat:         req.Lat,
		Lng:         req.Lng,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, v)
}

func (s *Server) listVenues(w http.ResponseWriter, r *http.Request) {
	venues, err := s.store.ListVenues(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, venues)
}

func (s *Server) getVenue(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	v, err := s.store.GetVenueByID(r.Context(), id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "venue not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	bundle, err := s.assembleBundle(r, v, true)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, bundle)
}

func (s *Server) deleteVenue(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteVenue(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) uploadFloor(w http.ResponseWriter, r *http.Request) {
	venueID := chi.URLParam(r, "id")
	if _, err := s.store.GetVenueByID(r.Context(), venueID); err != nil {
		writeErr(w, http.StatusNotFound, "venue not found")
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid multipart upload")
		return
	}

	levelNum, err := strconv.Atoi(r.FormValue("level_number"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "valid integer level_number is required")
		return
	}
	label := strings.TrimSpace(r.FormValue("label"))
	if label == "" {
		label = fmt.Sprintf("Floor %d", levelNum)
	}

	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "floorplan image file is required")
		return
	}
	defer file.Close()

	imgBytes, err := io.ReadAll(io.LimitReader(file, 32<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "failed reading image")
		return
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(imgBytes))
	if err != nil || cfg.Width == 0 || cfg.Height == 0 {
		writeErr(w, http.StatusBadRequest, "unsupported or corrupted image format (use PNG, JPEG, GIF, or WebP)")
		return
	}

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext == "" {
		ext = ".png"
	}
	key := fmt.Sprintf("floors/%s/%s%s", venueID, uuid.NewString(), ext)
	if err := s.blobs.Put(key, bytes.NewReader(imgBytes)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	floor, err := s.store.CreateFloor(r.Context(), models.Floor{
		VenueID:     venueID,
		LevelNumber: levelNum,
		Label:       label,
		ImageKey:    key,
		WidthPx:     cfg.Width,
		HeightPx:    cfg.Height,
	})
	if err != nil {
		_ = s.blobs.Delete(key)
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	floor.ImageURL = s.blobs.PublicURL(floor.ImageKey)

	var job *models.ProcessingJob
	if r.FormValue("auto_scan") == "true" {
		created, err := s.store.CreateJob(r.Context(), models.ProcessingJob{
			VenueID:  venueID,
			FloorID:  &floor.ID,
			JobType:  "IMAGE_SCAN",
			InputKey: key,
		})
		if err == nil {
			s.jobsEnqueued.Inc()
			job = &created
		}
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"floor": floor,
		"job":   job,
	})
}

func (s *Server) deleteFloor(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteFloor(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) uploadVideo(w http.ResponseWriter, r *http.Request) {
	venueID := chi.URLParam(r, "id")
	if _, err := s.store.GetVenueByID(r.Context(), venueID); err != nil {
		writeErr(w, http.StatusNotFound, "venue not found")
		return
	}

	if err := r.ParseMultipartForm(512 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid video upload")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "video file is required")
		return
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext == "" {
		ext = ".mp4"
	}
	key := fmt.Sprintf("videos/%s/%s%s", venueID, uuid.NewString(), ext)
	if err := s.blobs.Put(key, file); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	var floorID *string
	if fid := strings.TrimSpace(r.FormValue("floor_id")); fid != "" {
		floorID = &fid
	}

	job, err := s.store.CreateJob(r.Context(), models.ProcessingJob{
		VenueID:  venueID,
		FloorID:  floorID,
		JobType:  "VIDEO_SCAN",
		InputKey: key,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.jobsEnqueued.Inc()

	writeJSON(w, http.StatusCreated, map[string]any{
		"video_key": key,
		"video_url": s.blobs.PublicURL(key),
		"job":       job,
	})
}

func (s *Server) enqueueJob(w http.ResponseWriter, r *http.Request) {
	venueID := chi.URLParam(r, "id")
	var req struct {
		FloorID  *string `json:"floor_id"`
		JobType  string  `json:"job_type"`
		InputKey string  `json:"input_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.JobType != "IMAGE_SCAN" && req.JobType != "VIDEO_SCAN" {
		writeErr(w, http.StatusBadRequest, "job_type must be IMAGE_SCAN or VIDEO_SCAN")
		return
	}
	if req.InputKey == "" {
		writeErr(w, http.StatusBadRequest, "input_key is required")
		return
	}
	job, err := s.store.CreateJob(r.Context(), models.ProcessingJob{
		VenueID:  venueID,
		FloorID:  req.FloorID,
		JobType:  req.JobType,
		InputKey: req.InputKey,
	})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.jobsEnqueued.Inc()
	writeJSON(w, http.StatusCreated, job)
}

func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j, err := s.store.GetJob(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "job not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, j)
}

func (s *Server) createSpot(w http.ResponseWriter, r *http.Request) {
	venueID := chi.URLParam(r, "id")
	var sp models.Spot
	if err := json.NewDecoder(r.Body).Decode(&sp); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	sp.VenueID = venueID
	sp.Name = strings.TrimSpace(sp.Name)
	if sp.Name == "" {
		writeErr(w, http.StatusBadRequest, "spot name is required")
		return
	}
	if !validNormCoord(sp.XNorm) || !validNormCoord(sp.YNorm) {
		writeErr(w, http.StatusBadRequest, "x_norm and y_norm must be between 0.0 and 1.0")
		return
	}
	created, err := s.store.CreateSpot(r.Context(), sp)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hydrateSpot(&created)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) updateSpot(w http.ResponseWriter, r *http.Request) {
	var p store.SpotPatch
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	if !validNormCoord(p.XNorm) || !validNormCoord(p.YNorm) {
		writeErr(w, http.StatusBadRequest, "x_norm and y_norm must be between 0.0 and 1.0")
		return
	}
	updated, err := s.store.UpdateSpot(r.Context(), chi.URLParam(r, "id"), p)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "spot not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hydrateSpot(&updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) deleteSpot(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteSpot(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) createConnector(w http.ResponseWriter, r *http.Request) {
	venueID := chi.URLParam(r, "id")
	var c models.Connector
	if err := json.NewDecoder(r.Body).Decode(&c); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}
	c.VenueID = venueID
	if strings.TrimSpace(c.ShaftCode) == "" {
		writeErr(w, http.StatusBadRequest, "shaft_code is required")
		return
	}
	if c.ConnectorType != "elevator" && c.ConnectorType != "stairs" && c.ConnectorType != "escalator" {
		writeErr(w, http.StatusBadRequest, "connector_type must be elevator, stairs, or escalator")
		return
	}
	if len(c.Nodes) < 2 {
		writeErr(w, http.StatusBadRequest, "connector requires nodes on at least 2 floors")
		return
	}
	created, err := s.store.CreateConnector(r.Context(), c)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) deleteConnector(w http.ResponseWriter, r *http.Request) {
	if err := s.store.DeleteConnector(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) publishVenue(w http.ResponseWriter, r *http.Request) {
	venueID := chi.URLParam(r, "id")
	v, err := s.store.GetVenueByID(r.Context(), venueID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "venue not found")
		return
	}
	floors, err := s.store.ListFloors(r.Context(), venueID)
	if err != nil || len(floors) == 0 {
		writeErr(w, http.StatusBadRequest, "upload at least one floorplan image before publishing")
		return
	}
	if err := s.store.PublishVenue(r.Context(), venueID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"published":  true,
		"slug":       v.Slug,
		"share_path": "/v/" + v.Slug,
		"share_url":  s.cfg.PublicBaseURL + "/v/" + v.Slug,
	})
}

func (s *Server) exportVenueZip(w http.ResponseWriter, r *http.Request) {
	v, err := s.store.GetVenueByID(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "venue not found")
		return
	}
	bundle, err := s.assembleBundle(r, v, false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	zipBytes, err := exporter.BuildStaticZip(bundle, s.blobs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-cartodeck.zip"`, v.Slug))
	w.Header().Set("Content-Length", strconv.Itoa(len(zipBytes)))
	_, _ = w.Write(zipBytes)
}

func (s *Server) getPublicVenue(w http.ResponseWriter, r *http.Request) {
	v, err := s.store.GetVenueBySlug(r.Context(), chi.URLParam(r, "slug"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "map not found")
		return
	}
	if !v.Published {
		writeErr(w, http.StatusNotFound, "map is not published yet")
		return
	}
	bundle, err := s.assembleBundle(r, v, false)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, bundle)
}

func (s *Server) getPublicDirections(w http.ResponseWriter, r *http.Request) {
	v, err := s.store.GetVenueBySlug(r.Context(), chi.URLParam(r, "slug"))
	if err != nil || !v.Published {
		writeErr(w, http.StatusNotFound, "map not found")
		return
	}
	toID := r.URL.Query().Get("to_spot")
	if toID == "" {
		writeErr(w, http.StatusBadRequest, "to_spot query parameter is required")
		return
	}
	fromID := r.URL.Query().Get("from_spot")
	accessible := r.URL.Query().Get("accessible") == "true"

	floors, err := s.store.ListFloors(r.Context(), v.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	spots, err := s.store.ListSpots(r.Context(), v.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	connectors, err := s.store.ListConnectors(r.Context(), v.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	var fromSpot, toSpot *models.Spot
	for i := range spots {
		if spots[i].ID == toID {
			toSpot = &spots[i]
		}
		if fromID != "" && spots[i].ID == fromID {
			fromSpot = &spots[i]
		} else if fromID == "" && spots[i].IsEntrance && spots[i].FloorID != nil {
			fromSpot = &spots[i]
		}
	}
	if toSpot == nil {
		writeErr(w, http.StatusNotFound, "destination spot not found")
		return
	}
	if fromSpot == nil {
		// Fall back to the first pinned spot as a logical origin if no explicit entrance was marked.
		for i := range spots {
			if spots[i].FloorID != nil && spots[i].ID != toSpot.ID {
				fromSpot = &spots[i]
				break
			}
		}
	}
	if fromSpot == nil {
		writeErr(w, http.StatusBadRequest, "mark an entrance spot on a floor to compute indoor directions")
		return
	}

	steps, err := routing.ComputeDirections(floors, connectors, *fromSpot, *toSpot, accessible)
	if err != nil {
		writeErr(w, http.StatusUnprocessableEntity, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"from_spot": fromSpot,
		"to_spot":   toSpot,
		"steps":     steps,
	})
}

func (s *Server) claimNextJob(w http.ResponseWriter, r *http.Request) {
	job, err := s.store.ClaimNextJob(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if job == nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	venue, err := s.store.GetVenueByID(r.Context(), job.VenueID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	floors, err := s.store.ListFloors(r.Context(), job.VenueID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"job":       job,
		"venue":     venue,
		"floors":    floors,
		"input_url": s.blobs.PublicURL(job.InputKey),
	})
}

func (s *Server) uploadInternalBlob(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid multipart upload")
		return
	}
	key := strings.TrimSpace(r.FormValue("key"))
	if key == "" {
		writeErr(w, http.StatusBadRequest, "key is required")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "file is required")
		return
	}
	defer file.Close()
	if err := s.blobs.Put(key, file); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]string{
		"key": key,
		"url": s.blobs.PublicURL(key),
	})
}

func (s *Server) completeJob(w http.ResponseWriter, r *http.Request) {
	jobID := chi.URLParam(r, "id")
	job, err := s.store.GetJob(r.Context(), jobID)
	if err != nil {
		writeErr(w, http.StatusNotFound, "job not found")
		return
	}

	var req struct {
		DetectedGPS string `json:"detected_gps"`
		RawAIJSON   string `json:"raw_ai_json"`
		AutoFloors  []struct {
			TempKey     string `json:"temp_key"`
			LevelNumber int    `json:"level_number"`
			Label       string `json:"label"`
			ImageKey    string `json:"image_key"`
			WidthPx     int    `json:"width_px"`
			HeightPx    int    `json:"height_px"`
		} `json:"auto_floors"`
		AutoConnectors []struct {
			ShaftCode     string `json:"shaft_code"`
			ConnectorType string `json:"connector_type"`
			Nodes         []struct {
				FloorID      string  `json:"floor_id"`
				FloorTempKey string  `json:"floor_temp_key"`
				XNorm        float64 `json:"x_norm"`
				YNorm        float64 `json:"y_norm"`
			} `json:"nodes"`
		} `json:"auto_connectors"`
		Spots []struct {
			FloorID        *string  `json:"floor_id"`
			FloorTempKey   string   `json:"floor_temp_key"`
			FloorHint      string   `json:"floor_hint"`
			Name           string   `json:"name"`
			Category       string   `json:"category"`
			Details        string   `json:"details"`
			SpatialClues   string   `json:"spatial_clues"`
			VisibleSignage string   `json:"visible_signage"`
			XNorm          *float64 `json:"x_norm"`
			YNorm          *float64 `json:"y_norm"`
			VideoStartSec  int      `json:"video_start_sec"`
			VideoEndSec    int      `json:"video_end_sec"`
			ThumbnailKey   string   `json:"thumbnail_key"`
			IsEntrance     bool     `json:"is_entrance"`
		} `json:"spots"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid json")
		return
	}

	floors, _ := s.store.ListFloors(r.Context(), job.VenueID)
	byLevel := make(map[int]string, len(floors))
	for _, f := range floors {
		byLevel[f.LevelNumber] = f.ID
	}

	tempFloorID := make(map[string]string, len(req.AutoFloors))
	floorsCreated := 0
	for _, af := range req.AutoFloors {
		if existingID, ok := byLevel[af.LevelNumber]; ok {
			tempFloorID[af.TempKey] = existingID
			continue
		}
		created, err := s.store.CreateFloor(r.Context(), models.Floor{
			VenueID:     job.VenueID,
			LevelNumber: af.LevelNumber,
			Label:       af.Label,
			ImageKey:    af.ImageKey,
			WidthPx:     af.WidthPx,
			HeightPx:    af.HeightPx,
		})
		if err != nil {
			writeErr(w, http.StatusInternalServerError, fmt.Sprintf("create auto floor %q: %v", af.Label, err))
			return
		}
		byLevel[af.LevelNumber] = created.ID
		tempFloorID[af.TempKey] = created.ID
		floors = append(floors, created)
		floorsCreated++
	}

	for _, ac := range req.AutoConnectors {
		seenFloor := map[string]bool{}
		var nodes []models.ConnectorNode
		for _, n := range ac.Nodes {
			fid := n.FloorID
			if fid == "" && n.FloorTempKey != "" {
				fid = tempFloorID[n.FloorTempKey]
			}
			if fid == "" || seenFloor[fid] {
				continue
			}
			seenFloor[fid] = true
			nodes = append(nodes, models.ConnectorNode{
				FloorID: fid,
				XNorm:   n.XNorm,
				YNorm:   n.YNorm,
			})
		}
		if len(nodes) >= 2 {
			_, _ = s.store.CreateConnector(r.Context(), models.Connector{
				VenueID:       job.VenueID,
				ShaftCode:     ac.ShaftCode,
				ConnectorType: ac.ConnectorType,
				Nodes:         nodes,
			})
		}
	}

	drafts := make([]models.Spot, 0, len(req.Spots))
	for _, in := range req.Spots {
		floorID := in.FloorID
		if floorID == nil && in.FloorTempKey != "" {
			if resolved, ok := tempFloorID[in.FloorTempKey]; ok {
				idCopy := resolved
				floorID = &idCopy
			}
		}
		if floorID == nil && job.FloorID != nil {
			floorID = job.FloorID
		}
		if floorID == nil && in.FloorHint != "" {
			floorID = matchFloorHint(floors, in.FloorHint)
		}
		videoKey := ""
		if job.JobType == "VIDEO_SCAN" {
			videoKey = job.InputKey
		}
		drafts = append(drafts, models.Spot{
			VenueID:        job.VenueID,
			FloorID:        floorID,
			JobID:          &job.ID,
			Name:           in.Name,
			Category:       in.Category,
			Details:        in.Details,
			SpatialClues:   in.SpatialClues,
			VisibleSignage: in.VisibleSignage,
			FloorHint:      in.FloorHint,
			XNorm:          in.XNorm,
			YNorm:          in.YNorm,
			VideoKey:       videoKey,
			VideoStartSec:  in.VideoStartSec,
			VideoEndSec:    in.VideoEndSec,
			ThumbnailKey:   in.ThumbnailKey,
			IsEntrance:     in.IsEntrance,
			Verified:       false,
		})
	}

	if err := s.store.CompleteJob(r.Context(), job.ID, req.DetectedGPS, req.RawAIJSON, drafts); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.jobsCompleted.Inc()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "READY_FOR_REVIEW",
		"spots_created":  len(drafts),
		"floors_created": floorsCreated,
	})
}

func (s *Server) failJob(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ErrorMsg string `json:"error_msg"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if err := s.store.FailJob(r.Context(), chi.URLParam(r, "id"), req.ErrorMsg); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "FAILED"})
}

func (s *Server) assembleBundle(r *http.Request, v models.Venue, includeJobs bool) (models.VenueBundle, error) {
	floors, err := s.store.ListFloors(r.Context(), v.ID)
	if err != nil {
		return models.VenueBundle{}, err
	}
	for i := range floors {
		floors[i].ImageURL = s.blobs.PublicURL(floors[i].ImageKey)
	}
	spots, err := s.store.ListSpots(r.Context(), v.ID)
	if err != nil {
		return models.VenueBundle{}, err
	}
	for i := range spots {
		s.hydrateSpot(&spots[i])
	}
	connectors, err := s.store.ListConnectors(r.Context(), v.ID)
	if err != nil {
		return models.VenueBundle{}, err
	}
	var jobs []models.ProcessingJob
	if includeJobs {
		jobs, _ = s.store.ListJobs(r.Context(), v.ID)
	}
	return models.VenueBundle{
		Venue:        v,
		Floors:       floors,
		Spots:        spots,
		Connectors:   connectors,
		Jobs:         jobs,
		OutdoorLinks: geocode.BuildOutdoorLinks(v.Lat, v.Lng, v.Address),
	}, nil
}

func (s *Server) hydrateSpot(sp *models.Spot) {
	sp.ThumbnailURL = s.blobs.PublicURL(sp.ThumbnailKey)
	sp.VideoURL = s.blobs.PublicURL(sp.VideoKey)
}

func matchFloorHint(floors []models.Floor, hint string) *string {
	lh := strings.ToLower(strings.TrimSpace(hint))
	for _, f := range floors {
		if strings.Contains(lh, strings.ToLower(f.Label)) || strings.Contains(strings.ToLower(f.Label), lh) {
			id := f.ID
			return &id
		}
		if f.LevelNumber == 0 && (strings.Contains(lh, "ground") || lh == "g" || lh == "0") {
			id := f.ID
			return &id
		}
		if strings.Contains(lh, strconv.Itoa(f.LevelNumber)) {
			id := f.ID
			return &id
		}
	}
	if len(floors) > 0 {
		id := floors[0].ID
		return &id
	}
	return nil
}

func validNormCoord(v *float64) bool {
	if v == nil {
		return true
	}
	return *v >= 0.0 && *v <= 1.0
}

func slugify(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = nonAlnum.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "place"
	}
	return s
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}
