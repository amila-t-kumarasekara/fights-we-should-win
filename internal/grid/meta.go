package grid

import (
	"encoding/csv"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// DataDir returns the GRID data clone location from STL_DATA_DIR, defaulting
// to a sibling checkout of the starter repository.
func DataDir() string {
	if d := os.Getenv("STL_DATA_DIR"); d != "" {
		return d
	}
	return "../stl-hackathon-2026-grid-starter"
}

// ReadCSV reads a CSV file into maps keyed by header name. When title is not
// empty, rows whose "title" column differs are dropped.
func ReadCSV(path, title string) ([]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	header, err := r.Read()
	if err != nil {
		return nil, err
	}
	var out []map[string]string
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		m := make(map[string]string, len(header))
		for i, h := range header {
			if i < len(rec) {
				m[h] = rec[i]
			}
		}
		if title != "" && m["title"] != "" && m["title"] != title {
			continue
		}
		out = append(out, m)
	}
	return out, nil
}

// LoLPath joins a path relative to the data dir.
func LoLPath(dataDir string, rel ...string) string {
	return filepath.Join(append([]string{dataDir}, rel...)...)
}

// League extracts the league from an event name, e.g. "LCS - Split 1 2026" -> "LCS".
func League(event string) string {
	if i := strings.Index(event, " - "); i > 0 {
		return strings.TrimSpace(event[:i])
	}
	return event
}
