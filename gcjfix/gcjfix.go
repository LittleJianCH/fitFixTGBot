// Package gcjfix provides GCJ-02 (Mars coordinate system) to WGS-84 coordinate
// correction and FIT file fixing functionality.
//
// This is an independent module with no dependencies on the Telegram bot code
// or any third-party FIT libraries.  The coordinate conversion uses the
// standard GCJ-02 ↔ WGS-84 algorithm with iterative refinement for sub-meter
// accuracy.  The FIT file processor uses a minimal built-in binary parser.
package gcjfix

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

// ---------------------------------------------------------------------------
// Pure coordinate conversion (zero external dependencies)
// ---------------------------------------------------------------------------

const (
	a  = 6378245.0             // semi-major axis (Krasovsky 1940)
	ee = 0.00669342162296594323 // eccentricity squared
)

// outOfChina returns true when the point lies outside the Chinese bounding box.
func outOfChina(lat, lon float64) bool {
	return !(73.66 < lon && lon < 135.05 && 3.86 < lat && lat < 53.55)
}

func transformLat(x, y float64) float64 {
	r := -100.0 + 2.0*x + 3.0*y + 0.2*y*y + 0.1*x*y + 0.2*math.Sqrt(math.Abs(x))
	r += (20.0*math.Sin(6.0*x*math.Pi) + 20.0*math.Sin(2.0*x*math.Pi)) * 2.0 / 3.0
	r += (20.0*math.Sin(y*math.Pi) + 40.0*math.Sin(y/3.0*math.Pi)) * 2.0 / 3.0
	r += (160.0*math.Sin(y/12.0*math.Pi) + 320.0*math.Sin(y*math.Pi/30.0)) * 2.0 / 3.0
	return r
}

func transformLon(x, y float64) float64 {
	r := 300.0 + x + 2.0*y + 0.1*x*x + 0.1*x*y + 0.1*math.Sqrt(math.Abs(x))
	r += (20.0*math.Sin(6.0*x*math.Pi) + 20.0*math.Sin(2.0*x*math.Pi)) * 2.0 / 3.0
	r += (20.0*math.Sin(x*math.Pi) + 40.0*math.Sin(x/3.0*math.Pi)) * 2.0 / 3.0
	r += (150.0*math.Sin(x/12.0*math.Pi) + 300.0*math.Sin(x/30.0*math.Pi)) * 2.0 / 3.0
	return r
}

// WGS84ToGCJ02 converts WGS-84 coordinates to GCJ-02 (forward offset).
func WGS84ToGCJ02(lat, lon float64) (float64, float64) {
	if outOfChina(lat, lon) {
		return lat, lon
	}
	dlat := transformLat(lon-105.0, lat-35.0)
	dlon := transformLon(lon-105.0, lat-35.0)
	rad := lat / 180.0 * math.Pi
	m := 1.0 - ee*math.Sin(rad)*math.Sin(rad)
	sq := math.Sqrt(m)
	dlat = (dlat * 180.0) / ((a * (1.0 - ee)) / (m * sq) * math.Pi)
	dlon = (dlon * 180.0) / (a / sq * math.Cos(rad) * math.Pi)
	return lat + dlat, lon + dlon
}

// GCJ02ToWGS84 converts GCJ-02 coordinates to WGS-84 using iterative
// refinement.  Achieves sub-1e-9 degree residual (sub-millimeter accuracy).
func GCJ02ToWGS84(lat, lon float64) (float64, float64) {
	if outOfChina(lat, lon) {
		return lat, lon
	}
	wlat, wlon := lat, lon
	for i := 0; i < 30; i++ {
		glat, glon := WGS84ToGCJ02(wlat, wlon)
		dlat, dlon := glat-lat, glon-lon
		wlat -= dlat
		wlon -= dlon
		if math.Abs(dlat) < 1e-9 && math.Abs(dlon) < 1e-9 {
			break
		}
	}
	return wlat, wlon
}

// Haversine returns the great-circle distance in meters between two
// (lat, lon) points.
func Haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000
	p := math.Pi / 180.0
	dlat := (lat2 - lat1) * p
	dlon := (lon2 - lon1) * p
	x := math.Sin(dlat/2.0)*math.Sin(dlat/2.0) +
		math.Cos(lat1*p)*math.Cos(lat2*p)*math.Sin(dlon/2.0)*math.Sin(dlon/2.0)
	return 2.0 * r * math.Asin(math.Sqrt(x))
}

// ---------------------------------------------------------------------------
// Minimal FIT binary parser / fixer
// ---------------------------------------------------------------------------

// FIT message constants we care about.
const (
	fitGlobalRecord uint16 = 20
	fitFieldPosLat  byte   = 0
	fitFieldPosLong byte   = 1
)

// FIT CRC-16 table (nibble-based, 16 entries).
// This is a Garmin-specific variant using polynomial 0x1021, operating
// on 4-bit nibbles rather than full bytes.
var fitCRCTable = [16]uint16{
	0x0000, 0xCC01, 0xD801, 0x1400, 0xF001, 0x3C00, 0x2800, 0xE401,
	0xA001, 0x6C00, 0x7800, 0xB401, 0x5000, 0x9C01, 0x8801, 0x4400,
}

// fitCRC16 computes the FIT-specific CRC-16 over data.
// Uses the nibble-based algorithm from the Garmin FIT SDK.
func fitCRC16(data []byte) uint16 {
	var crc uint16
	for _, b := range data {
		// lower 4 bits
		tmp := fitCRCTable[crc&0xF]
		crc = (crc >> 4) & 0x0FFF
		crc = crc ^ tmp ^ fitCRCTable[b&0xF]
		// upper 4 bits
		tmp = fitCRCTable[crc&0xF]
		crc = (crc >> 4) & 0x0FFF
		crc = crc ^ tmp ^ fitCRCTable[(b>>4)&0xF]
	}
	return crc
}

// fieldInfo describes one field in a FIT definition message.
type fieldInfo struct {
	num  byte // field definition number
	size byte // size in bytes
}

// defMsg tracks the layout for one local message type.
type defMsg struct {
	globalNum uint16
	arch      byte // 0 = little-endian, 1 = big-endian
	fields    []fieldInfo
}

// semicirclesToDeg converts FIT semicircles to decimal degrees.
func semicirclesToDeg(sc int32) float64 {
	return float64(sc) * (180.0 / float64(1<<31))
}

// degToSemicircles converts decimal degrees to FIT semicircles.
func degToSemicircles(deg float64) int32 {
	return int32(math.Round(deg / (180.0 / float64(1<<31))))
}

// FixFitFile reads a FIT file from input, converts all record position
// coordinates from GCJ-02 to WGS-84, and returns the corrected FIT file
// bytes and the number of fixed points.
//
// All other fields (power, heart rate, elevation, time, laps, sessions)
// are preserved unchanged.  The CRC is recomputed.
func FixFitFile(input []byte) ([]byte, int, error) {
	// ----- validate header --------------------------------------------------
	if len(input) < 12 {
		return nil, 0, fmt.Errorf("file too small for FIT header: %d bytes", len(input))
	}
	hdrSize := int(input[0])
	if hdrSize < 12 || hdrSize > len(input) {
		return nil, 0, fmt.Errorf("invalid header size: %d", hdrSize)
	}
	if string(input[8:12]) != ".FIT" {
		return nil, 0, fmt.Errorf("not a FIT file (missing .FIT magic)")
	}

	dataSize := int(binary.LittleEndian.Uint32(input[4:8]))
	dataStart := hdrSize
	dataEnd := dataStart + dataSize
	if dataEnd > len(input) {
		return nil, 0, fmt.Errorf("data section exceeds file length")
	}
	hasCRC := hdrSize >= 14

	// ----- make a working copy of the data section --------------------------
	data := input[dataStart:dataEnd]
	fixed := make([]byte, len(data))
	copy(fixed, data)

	// ----- walk records -----------------------------------------------------
	defs := make(map[byte]*defMsg) // local msg type → definition
	pos := 0
	n := 0

	for pos < len(fixed) {
		recHeader := fixed[pos]
		pos++

		// FIT Record Header (per Garmin SDK):
		//   Bit 7: 0 = normal, 1 = compressed timestamp
		//   Normal:   bit 6 = 1 → definition, bit 6 = 0 → data
		//   Compressed: always data; bits 5-6 = local msg type (0-3)

		isCompressed := (recHeader & 0x80) != 0

		var localMsgType byte
		if isCompressed {
			localMsgType = (recHeader >> 5) & 0x03 // bits 5-6
		} else {
			localMsgType = recHeader & 0x0F // bits 0-3
		}

		// --- Definition message (normal header, bit 6 = 1) ---
		if !isCompressed && (recHeader&0x40) != 0 {
			if pos+5 > len(fixed) {
				break
			}
			pos++ // reserved byte
			arch := fixed[pos]
			pos++
			globalNum := binary.LittleEndian.Uint16(fixed[pos : pos+2])
			pos += 2
			numFields := int(fixed[pos])
			pos++

			d := &defMsg{
				globalNum: globalNum,
				arch:      arch,
				fields:    make([]fieldInfo, 0, numFields),
			}
			for i := 0; i < numFields && pos+2 < len(fixed); i++ {
				d.fields = append(d.fields, fieldInfo{
					num:  fixed[pos],
					size: fixed[pos+1],
					// fixed[pos+2] is base type, we don't need it
				})
				pos += 3
			}
			// Skip developer field definitions if present
			if numFields > 0 && pos < len(fixed) {
				devByte := fixed[pos]
				if (devByte & 0x20) != 0 {
					numDevFields := int(devByte & 0x1F)
					pos++
					pos += numDevFields * 3
				}
			}
			defs[localMsgType] = d
			continue
		}

		// --- Data message (normal bit 6=0, or compressed timestamp) ---
		if isCompressed {
			// Consume remaining 2 bytes of the 3-byte compressed header
			if pos+2 > len(fixed) {
				break
			}
			pos += 2
		}

		d, ok := defs[localMsgType]
		if !ok || d.globalNum != fitGlobalRecord {
			// Not a record message — skip by definition data size.
			dataLen := 0
			if ok {
				for _, f := range d.fields {
					dataLen += int(f.size)
				}
			} else {
				break // unknown definition, can't proceed
			}
			if pos+dataLen > len(fixed) {
				break
			}
			pos += dataLen
			continue
		}

		// --- Record data message: compute field offsets, fix coords ----------
		dataLen := 0
		var latOff, lonOff int = -1, -1
		off := 0
		for _, f := range d.fields {
			if f.num == fitFieldPosLat {
				latOff = off
			}
			if f.num == fitFieldPosLong {
				lonOff = off
			}
			off += int(f.size)
			dataLen += int(f.size)
		}
		if pos+dataLen > len(fixed) {
			break
		}

		if latOff >= 0 && lonOff >= 0 {
			var bo binary.ByteOrder = binary.LittleEndian
			if d.arch == 1 {
				bo = binary.BigEndian
			}
			rawLat := int32(bo.Uint32(fixed[pos+latOff : pos+latOff+4]))
			rawLon := int32(bo.Uint32(fixed[pos+lonOff : pos+lonOff+4]))

			latDeg := semicirclesToDeg(rawLat)
			lonDeg := semicirclesToDeg(rawLon)

			newLatDeg, newLonDeg := GCJ02ToWGS84(latDeg, lonDeg)

			newLat := degToSemicircles(newLatDeg)
			newLon := degToSemicircles(newLonDeg)

			bo.PutUint32(fixed[pos+latOff:pos+latOff+4], uint32(newLat))
			bo.PutUint32(fixed[pos+lonOff:pos+lonOff+4], uint32(newLon))
			n++
		}

		pos += dataLen
	}

	// ----- assemble output --------------------------------------------------
	var out bytes.Buffer
	out.Write(input[:hdrSize])
	out.Write(fixed)
	if hasCRC {
		crc := fitCRC16(fixed)
		var crcBuf [2]byte
		binary.LittleEndian.PutUint16(crcBuf[:], crc)
		out.Write(crcBuf[:])
	}

	return out.Bytes(), n, nil
}
