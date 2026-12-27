package handlers

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/cartodeck/cartodeck/services/api/internal/blob"
	"github.com/cartodeck/cartodeck/services/api/internal/config"
	"github.com/cartodeck/cartodeck/services/api/internal/models"
	"github.com/cartodeck/cartodeck/services/api/internal/store"
)

func makeTestPNG(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 255, A: 255})
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	tmp := t.TempDir()
	st, err := store.Open("sqlite", filepath.Join(tmp, "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	bl, err := blob.NewLocalFSStore(filepath.Join(tmp, "media"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{
		Port:          "8080",
		DBDriver:      "sqlite",
		PublicBaseURL: "http://localhost:8080",
		EnableGeocode: false,
	}
	srv := NewServer(cfg, st, bl, nil, nil)
	return srv.Router()
}

func TestEndToEndVenueWorkflow(t *testing.T) {
	h := newTestRouter(t)

	// 1. Create Venue
	lat, lng := 12.9716, 77.5946
	createBody, _ := json.Marshal(map[string]any{
		"name":    "Open Mall",
		"address": "MG Road",
		"lat":     lat,
		"lng":     lng,
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/venues", bytes.NewReader(createBody))
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create venue status=%d body=%s", rec.Code, rec.Body.String())
	}
	var venue models.Venue
	_ = json.Unmarshal(rec.Body.Bytes(), &venue)

	// 2. Upload two floorplan PNGs (level 0 with auto_scan, level 1 without)
	uploadFloor := func(level, label, autoScan string) models.Floor {
		var body bytes.Buffer
		mw := multipart.NewWriter(&body)
		_ = mw.WriteField("level_number", level)
		_ = mw.WriteField("label", label)
		_ = mw.WriteField("auto_scan", autoScan)
		fw, _ := mw.CreateFormFile("file", "floor.png")
		_, _ = fw.Write(makeTestPNG(1000, 800))
		_ = mw.Close()

		r := httptest.NewRecorder()
		rq := httptest.NewRequest(http.MethodPost, "/api/venues/"+venue.ID+"/floors", &body)
		rq.Header.Set("Content-Type", mw.FormDataContentType())
		h.ServeHTTP(r, rq)
		if r.Code != http.StatusCreated {
			t.Fatalf("upload floor status=%d body=%s", r.Code, r.Body.String())
		}
		var out struct {
			Floor models.Floor `json:"floor"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &out)
		if out.Floor.WidthPx != 1000 || out.Floor.HeightPx != 800 {
			t.Fatalf("unexpected dimensions %dx%d", out.Floor.WidthPx, out.Floor.HeightPx)
		}
		return out.Floor
	}

	f0 := uploadFloor("0", "Ground Floor", "true")
	f1 := uploadFloor("1", "Floor 1", "false")

	// 3. Worker claims and completes the IMAGE_SCAN job
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/internal/jobs/claim", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("claim job status=%d body=%s", rec.Code, rec.Body.String())
	}
	var claimed struct {
		Job models.ProcessingJob `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &claimed)

	completePayload, _ := json.Marshal(map[string]any{
		"spots": []map[string]any{
			{
				"floor_id":    f0.ID,
				"name":        "Main Entrance",
				"category":    "entrance",
				"x_norm":      0.1,
				"y_norm":      0.9,
				"is_entrance": true,
			},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/internal/jobs/"+claimed.Job.ID+"/complete", bytes.NewReader(completePayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("complete job status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Add a spot on Floor 1 & an Elevator connector
	x1, y1 := 0.8, 0.2
	spotBody, _ := json.Marshal(map[string]any{
		"floor_id": f1.ID,
		"name":     "Bookshop",
		"category": "retail",
		"x_norm":   x1,
		"y_norm":   y1,
		"verified": true,
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/venues/"+venue.ID+"/spots", bytes.NewReader(spotBody)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create spot status=%d body=%s", rec.Code, rec.Body.String())
	}
	var bookshop models.Spot
	_ = json.Unmarshal(rec.Body.Bytes(), &bookshop)

	connBody, _ := json.Marshal(map[string]any{
		"shaft_code":     "ELEVATOR_A",
		"connector_type": "elevator",
		"nodes": []map[string]any{
			{"floor_id": f0.ID, "x_norm": 0.5, "y_norm": 0.5},
			{"floor_id": f1.ID, "x_norm": 0.5, "y_norm": 0.5},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/venues/"+venue.ID+"/connectors", bytes.NewReader(connBody)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create connector status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 5. Publish & query public map + directions + zip export
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/venues/"+venue.ID+"/publish", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("publish status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/v/"+venue.Slug, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("public venue status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/v/"+venue.Slug+"/directions?to_spot="+bookshop.ID, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("directions status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/venues/"+venue.ID+"/export", nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/zip" {
		t.Fatalf("export zip failed status=%d ctype=%s", rec.Code, rec.Header().Get("Content-Type"))
	}
}

func TestVideoOnlyAutoFloorGeneration(t *testing.T) {
	h := newTestRouter(t)

	// 1. Create Venue without uploading any floorplans
	createBody, _ := json.Marshal(map[string]any{"name": "Video Only Hub"})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/venues", bytes.NewReader(createBody)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("create venue status=%d", rec.Code)
	}
	var venue models.Venue
	_ = json.Unmarshal(rec.Body.Bytes(), &venue)

	// 2. Upload walkthrough video directly
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "walkthrough.mp4")
	_, _ = fw.Write([]byte("FAKE_MP4"))
	_ = mw.Close()

	rec = httptest.NewRecorder()
	rq := httptest.NewRequest(http.MethodPost, "/api/venues/"+venue.ID+"/video", &body)
	rq.Header.Set("Content-Type", mw.FormDataContentType())
	h.ServeHTTP(rec, rq)
	if rec.Code != http.StatusCreated {
		t.Fatalf("upload video status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 3. Worker claims job & returns auto-generated schematic floors + connector + spots
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/internal/jobs/claim", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("claim job status=%d", rec.Code)
	}
	var claimed struct {
		Job models.ProcessingJob `json:"job"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &claimed)

	completePayload, _ := json.Marshal(map[string]any{
		"auto_floors": []map[string]any{
			{"temp_key": "auto_0", "level_number": 0, "label": "Ground Floor", "image_key": "floors/g.png", "width_px": 1200, "height_px": 800},
			{"temp_key": "auto_1", "level_number": 1, "label": "Floor 1", "image_key": "floors/1.png", "width_px": 1200, "height_px": 800},
		},
		"auto_connectors": []map[string]any{
			{
				"shaft_code":     "ELEVATOR_A",
				"connector_type": "elevator",
				"nodes": []map[string]any{
					{"floor_temp_key": "auto_0", "x_norm": 0.88, "y_norm": 0.50},
					{"floor_temp_key": "auto_1", "x_norm": 0.88, "y_norm": 0.50},
				},
			},
		},
		"spots": []map[string]any{
			{"floor_temp_key": "auto_0", "name": "Entrance", "category": "entrance", "x_norm": 0.2, "y_norm": 0.5, "is_entrance": true},
			{"floor_temp_key": "auto_1", "name": "Gallery", "category": "landmark", "x_norm": 0.5, "y_norm": 0.5},
		},
	})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/internal/jobs/"+claimed.Job.ID+"/complete", bytes.NewReader(completePayload)))
	if rec.Code != http.StatusOK {
		t.Fatalf("complete job status=%d body=%s", rec.Code, rec.Body.String())
	}

	// 4. Venue can immediately be published and routed across auto-generated floors
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/venues/"+venue.ID+"/publish", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("publish status=%d body=%s", rec.Code, rec.Body.String())
	}

	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/public/v/"+venue.Slug, nil))
	var pub models.VenueBundle
	_ = json.Unmarshal(rec.Body.Bytes(), &pub)
	if len(pub.Floors) != 2 || len(pub.Connectors) != 1 || len(pub.Spots) != 2 {
		t.Fatalf("unexpected bundle floors=%d conn=%d spots=%d", len(pub.Floors), len(pub.Connectors), len(pub.Spots))
	}
}
