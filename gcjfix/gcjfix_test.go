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

// --- FIT CRC-16 tests --------------------------------------------------------

func TestFitCRCTable(t *testing.T) {
	// Verify the CRC table matches the Garmin FIT SDK reference values.
	expected := [16]uint16{
		0x0000, 0xCC01, 0xD801, 0x1400, 0xF001, 0x3C00, 0x2800, 0xE401,
		0xA001, 0x6C00, 0x7800, 0xB401, 0x5000, 0x9C01, 0x8801, 0x4400,
	}
	for i, v := range fitCRCTable {
		if v != expected[i] {
			t.Errorf("CRC table[%d]: got 0x%04X, want 0x%04X", i, v, expected[i])
		}
	}
}

func TestFitCRC16_Empty(t *testing.T) {
	if c := fitCRC16(nil); c != 0 {
		t.Errorf("CRC of nil: got 0x%04X, want 0x0000", c)
	}
	if c := fitCRC16([]byte{}); c != 0 {
		t.Errorf("CRC of empty: got 0x%04X, want 0x0000", c)
	}
}

func TestFitCRC16_KnownSequence(t *testing.T) {
	// Reference values computed via Python (verified against Garmin FIT SDK).
	tests := []struct {
		data []byte
		want uint16
	}{
		{[]byte{0x2E, 0x46, 0x49, 0x54}, 0x92DE}, // ".FIT"
		{[]byte{0x00}, 0x0000},
		{[]byte{0xFF}, 0x4040},
		{[]byte{0x00, 0x01, 0x02, 0x03}, 0xA110},
	}
	for _, tt := range tests {
		got := fitCRC16(tt.data)
		if got != tt.want {
			t.Errorf("fitCRC16(% 02X): got 0x%04X, want 0x%04X", tt.data, got, tt.want)
		}
	}
}

func TestFitCRC16_FullByteRange(t *testing.T) {
	// CRC of bytes 0-255 should be deterministic and match reference.
	data := make([]byte, 256)
	for i := range data {
		data[i] = byte(i)
	}
	const want uint16 = 0xBAD3
	if got := fitCRC16(data); got != want {
		t.Errorf("fitCRC16(0..255): got 0x%04X, want 0x%04X", got, want)
	}
}

func TestFitCRC16_RealFile(t *testing.T) {
	// Verify CRC matches for a known good FIT file.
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

	hdrSize := int(data[0])
	dataSize := int(uint32(data[4]) | uint32(data[5])<<8 | uint32(data[6])<<16 | uint32(data[7])<<24)

	// Compute CRC over data section and verify against stored CRC
	dataSection := data[hdrSize : hdrSize+dataSize]
	storedCRC := uint16(data[hdrSize+dataSize]) | uint16(data[hdrSize+dataSize+1])<<8
	computedCRC := fitCRC16(dataSection)

	if computedCRC != storedCRC {
		t.Errorf("%s: CRC mismatch: computed 0x%04X, stored 0x%04X",
			foundPath, computedCRC, storedCRC)
	} else {
		t.Logf("%s: CRC verified 0x%04X (%d data bytes)",
			foundPath, computedCRC, len(dataSection))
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
