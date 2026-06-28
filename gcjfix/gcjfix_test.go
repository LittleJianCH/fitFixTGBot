package gcjfix

import (
	"math"
	"os"
	"testing"
)

// Test coordinate conversion against known reference values.
// The GCJ-02 offset is typically 100–700 m inside China.
func TestGCJ02ToWGS84(t *testing.T) {
	// Hangzhou approximate center (GCJ-02)
	gcjLat, gcjLon := 30.2741, 120.1551
	wgsLat, wgsLon := GCJ02ToWGS84(gcjLat, gcjLon)

	// Round-trip should be stable
	gcjLat2, gcjLon2 := WGS84ToGCJ02(wgsLat, wgsLon)
	if math.Abs(gcjLat2-gcjLat) > 1e-7 || math.Abs(gcjLon2-gcjLon) > 1e-7 {
		t.Errorf("round-trip error: got (%f,%f), want (%f,%f)",
			gcjLat2, gcjLon2, gcjLat, gcjLon)
	}

	// The offset magnitude for Hangzhou should be roughly 300–700 m
	d := Haversine(gcjLat, gcjLon, wgsLat, wgsLon)
	if d < 100 || d > 1000 {
		t.Errorf("expected offset 100–1000 m for Hangzhou, got %.0f m", d)
	}
	t.Logf("Hangzhou GCJ-02 → WGS-84 offset: %.1f m", d)
}

func TestOutOfChina(t *testing.T) {
	// Tokyo (outside China)
	tokLat, tokLon := 35.6762, 139.6503
	wgsLat, wgsLon := GCJ02ToWGS84(tokLat, tokLon)
	if wgsLat != tokLat || wgsLon != tokLon {
		t.Error("coordinates outside China should not be modified")
	}

	// Shanghai (inside China)
	shLat, shLon := 31.2304, 121.4737
	wgsLat2, wgsLon2 := GCJ02ToWGS84(shLat, shLon)
	if wgsLat2 == shLat && wgsLon2 == shLon {
		t.Error("coordinates inside China should be modified")
	}
}

func TestHaversine(t *testing.T) {
	// Known distance: Beijing → Shanghai ≈ 1068 km
	bjLat, bjLon := 39.9042, 116.4074
	shLat, shLon := 31.2304, 121.4737
	d := Haversine(bjLat, bjLon, shLat, shLon)
	if d < 1_000_000 || d > 1_150_000 {
		t.Errorf("Beijing–Shanghai distance expected ~1068 km, got %.0f km", d/1000)
	}
}

// Test that a real Magene FIT file can be fixed and the output is valid.
func TestFixFitFile_RealFile(t *testing.T) {
	// Use a small test FIT file from the parent directory
	paths := []string{
		"../../MAGENE.fit",
		"../../MAGENE_C706_2026-06-28_085452_1349687.fit",
	}
	var foundPath string
	for _, p := range paths {
		if _, err := os.Stat(p); err == nil {
			foundPath = p
			break
		}
	}
	if foundPath == "" {
		t.Skip("no test FIT file found")
	}

	data, err := os.ReadFile(foundPath)
	if err != nil {
		t.Fatalf("read file: %v", err)
	}

	fixed, n, err := FixFitFile(data)
	if err != nil {
		t.Fatalf("FixFitFile: %v", err)
	}

	t.Logf("Fixed %d coordinate points in %s (%d → %d bytes)",
		n, foundPath, len(data), len(fixed))

	if n == 0 {
		t.Error("expected at least one fixed coordinate point")
	}

	// Verify the fixed file has a valid FIT header
	if len(fixed) < 12 || string(fixed[8:12]) != ".FIT" {
		t.Error("output is not a valid FIT file")
	}
}

// Verify coordinate fix precision matches Python reference.
func TestCoordinateFixPrecision(t *testing.T) {
	// Python: GCJ-02 (30.281530, 120.004020) → WGS-84 (30.283987, 119.999338)
	gcjLat, gcjLon := 30.281529994681478, 120.0040199328214
	wgsLat, wgsLon := GCJ02ToWGS84(gcjLat, gcjLon)
	if math.Abs(wgsLat-30.283987) > 1e-5 || math.Abs(wgsLon-119.999338) > 1e-5 {
		t.Errorf("coordinate mismatch: got (%f, %f), want (~30.283987, ~119.999338)",
			wgsLat, wgsLon)
	}
	t.Logf("Verified: GCJ-02 (%.6f,%.6f) → WGS-84 (%.6f,%.6f)", gcjLat, gcjLon, wgsLat, wgsLon)
}
