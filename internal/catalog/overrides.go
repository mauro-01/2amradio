package catalog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
)

// OverridesVersion is the schema version of data/location_overrides.json.
const OverridesVersion = 1

// Override is a persisted location fact about one station. Entries are written
// either by hand (source "manual") or by the optional enrichment step
// (source "nominatim"), and are reused on every later run so lookups are never
// repeated.
type Override struct {
	Timezone  string   `json:"timezone"`
	Source    string   `json:"source"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
	Place     string   `json:"place,omitempty"`
	UpdatedAt string   `json:"updated_at,omitempty"`
}

// Overrides is the content of data/location_overrides.json, keyed by station
// UUID.
type Overrides struct {
	Version  int                 `json:"version"`
	Stations map[string]Override `json:"stations"`

	dirty bool
}

// NewOverrides returns an empty overrides document.
func NewOverrides() *Overrides {
	return &Overrides{Version: OverridesVersion, Stations: map[string]Override{}}
}

// LoadOverrides reads path, returning an empty document when the file does not
// exist yet.
func LoadOverrides(path string) (*Overrides, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return NewOverrides(), nil
	}
	if err != nil {
		return nil, err
	}
	var ov Overrides
	if err := json.Unmarshal(data, &ov); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if ov.Stations == nil {
		ov.Stations = map[string]Override{}
	}
	if ov.Version == 0 {
		ov.Version = OverridesVersion
	}
	return &ov, nil
}

// Lookup returns the stored override for a station UUID.
func (o *Overrides) Lookup(uuid string) (Override, bool) {
	if o == nil || uuid == "" {
		return Override{}, false
	}
	v, ok := o.Stations[uuid]
	return v, ok
}

// Set stores an override and reports whether anything changed. Entries without
// a timezone are rejected: they would not help Resolve.
func (o *Overrides) Set(uuid string, entry Override) bool {
	if o == nil || uuid == "" || entry.Timezone == "" {
		return false
	}
	if existing, ok := o.Stations[uuid]; ok && reflect.DeepEqual(existing, entry) {
		return false
	}
	o.Stations[uuid] = entry
	o.dirty = true
	return true
}

// Dirty reports whether Set changed anything since the list was loaded.
func (o *Overrides) Dirty() bool {
	return o != nil && o.dirty
}

// Len returns the number of stored overrides.
func (o *Overrides) Len() int {
	if o == nil {
		return 0
	}
	return len(o.Stations)
}

// Save writes the overrides document atomically. Map keys are sorted by
// encoding/json, so the file is stable between runs.
func (o *Overrides) Save(path string) error {
	if o == nil {
		return nil
	}
	if o.Version == 0 {
		o.Version = OverridesVersion
	}
	if o.Stations == nil {
		o.Stations = map[string]Override{}
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(o); err != nil {
		return err
	}
	if err := WriteFileAtomic(path, buf.Bytes()); err != nil {
		return err
	}
	o.dirty = false
	return nil
}

// WriteFileAtomic writes data to path via a temporary file in the same
// directory, so readers never observe a partially written file.
func WriteFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
