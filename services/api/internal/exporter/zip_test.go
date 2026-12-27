package exporter

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"

	"github.com/cartodeck/cartodeck/services/api/internal/blob"
	"github.com/cartodeck/cartodeck/services/api/internal/models"
)

func TestBuildStaticZip(t *testing.T) {
	blobs, err := blob.NewLocalFSStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := blobs.Put("floors/v1/g.png", bytes.NewReader([]byte("PNGDATA"))); err != nil {
		t.Fatal(err)
	}

	fID := "f0"
	x, y := 0.4, 0.5
	bundle := models.VenueBundle{
		Venue: models.Venue{ID: "v1", Slug: "test-mall", Name: "Test Mall"},
		Floors: []models.Floor{
			{ID: fID, LevelNumber: 0, Label: "Ground", ImageKey: "floors/v1/g.png", WidthPx: 800, HeightPx: 600},
		},
		Spots: []models.Spot{
			{ID: "s1", FloorID: &fID, Name: "Lobby", XNorm: &x, YNorm: &y, Verified: true},
		},
	}

	zipBytes, err := BuildStaticZip(bundle, blobs)
	if err != nil {
		t.Fatalf("BuildStaticZip failed: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatal(err)
	}

	seen := map[string]bool{}
	for _, f := range zr.File {
		seen[f.Name] = true
		if f.Name == "index.html" {
			rc, _ := f.Open()
			var b bytes.Buffer
			_, _ = b.ReadFrom(rc)
			rc.Close()
			if !strings.Contains(b.String(), "Test Mall") {
				t.Fatalf("expected index.html to contain venue name")
			}
		}
	}
	for _, want := range []string{"index.html", "bundle.json", "assets/floors/v1/g.png"} {
		if !seen[want] {
			t.Fatalf("missing %s in exported zip", want)
		}
	}
}
