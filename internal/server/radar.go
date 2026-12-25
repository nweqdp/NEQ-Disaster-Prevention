package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"
)

const jmaRadarBase = "https://www.jma.go.jp/bosai/jmatile/data/nowc"

var jmaRadarClient = &http.Client{Timeout: 10 * time.Second}

type jmaRadarFrame struct {
	BaseTime  string   `json:"basetime"`
	ValidTime string   `json:"validtime"`
	Elements  []string `json:"elements"`
}

func registerRadar(mux *http.ServeMux) {
	mux.HandleFunc("/api/radar/times", radarTimes)
	mux.HandleFunc("/api/radar/tiles/", radarTile)
}

func radarTimes(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, jmaRadarBase+"/targetTimes_N1.json", nil)
	if err != nil {
		http.Error(w, "radar time request failed", http.StatusBadGateway)
		return
	}
	resp, err := jmaRadarClient.Do(req)
	if err != nil {
		http.Error(w, "JMA radar time list unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		http.Error(w, "JMA radar time list unavailable", http.StatusBadGateway)
		return
	}
	var frames []jmaRadarFrame
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&frames); err != nil {
		http.Error(w, "invalid JMA radar time list", http.StatusBadGateway)
		return
	}
	for _, frame := range frames {
		if validRadarTime(frame.BaseTime) && validRadarTime(frame.ValidTime) && contains(frame.Elements, "hrpns") {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(frame)
			return
		}
	}
	http.Error(w, "no current JMA radar frame", http.StatusBadGateway)
}

func radarTile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	parts := strings.Split(strings.Trim(path.Clean(strings.TrimPrefix(r.URL.Path, "/api/radar/tiles/")), "/"), "/")
	if len(parts) != 5 || !validRadarTime(parts[0]) || !validRadarTime(parts[1]) {
		http.NotFound(w, r)
		return
	}
	z, errZ := strconv.Atoi(parts[2])
	x, errX := strconv.Atoi(parts[3])
	y, errY := strconv.Atoi(strings.TrimSuffix(parts[4], ".png"))
	if errZ != nil || errX != nil || errY != nil || z < 4 || z > 9 || x < 0 || y < 0 || x >= 1<<z || y >= 1<<z || !strings.HasSuffix(parts[4], ".png") {
		http.Error(w, "invalid radar tile", http.StatusBadRequest)
		return
	}
	tile, err := getRadarTile(r, parts[0], parts[1], z, x, y)
	if err != nil {
		http.Error(w, "JMA radar tile unavailable", http.StatusBadGateway)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "public, max-age=60")
	_, _ = w.Write(tile)
}

// JMA omits some high-zoom tiles. When that happens, crop the matching
// quadrant from the next coarser tile so zooming does not leave holes.
func getRadarTile(r *http.Request, baseTime, validTime string, z, x, y int) ([]byte, error) {
	remoteURL := fmt.Sprintf("%s/%s/none/%s/surf/hrpns/%d/%d/%d.png", jmaRadarBase, baseTime, validTime, z, x, y)
	req, err := http.NewRequestWithContext(r.Context(), http.MethodGet, remoteURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := jmaRadarClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if readErr != nil {
			return nil, readErr
		}
		// Some odd zoom levels are returned as fully transparent placeholders.
		// Prefer real tiles, and fill only those placeholders from the parent.
		if z > 4 && z%2 == 1 && radarTileTransparent(data) {
			parent, parentErr := getRadarTile(r, baseTime, validTime, z-1, x/2, y/2)
			if parentErr != nil {
				return nil, parentErr
			}
			return cropRadarQuadrant(parent, x%2, y%2)
		}
		return data, nil
	}
	if resp.StatusCode != http.StatusNotFound || z <= 4 {
		return nil, fmt.Errorf("JMA returned %s", resp.Status)
	}
	parent, err := getRadarTile(r, baseTime, validTime, z-1, x/2, y/2)
	if err != nil {
		return nil, err
	}
	return cropRadarQuadrant(parent, x%2, y%2)
}

func radarTileTransparent(data []byte) bool {
	decoded, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return false
	}
	bounds := decoded.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, alpha := decoded.At(x, y).RGBA()
			if alpha != 0 {
				return false
			}
		}
	}
	return true
}

func cropRadarQuadrant(parent []byte, quadrantX, quadrantY int) ([]byte, error) {
	decoded, err := png.Decode(bytes.NewReader(parent))
	if err != nil {
		return nil, err
	}
	bounds := decoded.Bounds()
	quarterW, quarterH := bounds.Dx()/2, bounds.Dy()/2
	if quarterW == 0 || quarterH == 0 {
		return nil, fmt.Errorf("invalid parent radar tile")
	}
	const size = 256
	resized := image.NewRGBA(image.Rect(0, 0, size, size))
	for py := 0; py < size; py++ {
		for px := 0; px < size; px++ {
			sx := bounds.Min.X + quadrantX*quarterW + px*quarterW/size
			sy := bounds.Min.Y + quadrantY*quarterH + py*quarterH/size
			resized.Set(px, py, color.RGBAModel.Convert(decoded.At(sx, sy)))
		}
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, resized); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
}

func validRadarTime(value string) bool {
	if len(value) != 14 {
		return false
	}
	_, err := time.Parse("20060102150405", value)
	return err == nil
}

func contains(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
