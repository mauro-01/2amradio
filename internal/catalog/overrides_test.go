package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadOverridesMissingFileIsEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "location_overrides.json")
	ov, err := LoadOverrides(path)
	if err != nil {
		t.Fatalf("LoadOverrides: %v", err)
	}
	if ov.Len() != 0 {
		t.Errorf("Len = %d, want 0", ov.Len())
	}
	if ov.Version != OverridesVersion {
		t.Errorf("Version = %d, want %d", ov.Version, OverridesVersion)
	}
	if ov.Dirty() {
		t.Error("fresh overrides should not be dirty")
	}
}

func TestOverridesSetAndSaveRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "data", "location_overrides.json")
	ov := NewOverrides()

	lat, lon := 55.75, 37.62
	entry := Override{
		Timezone:  "Europe/Moscow",
		Source:    "nominatim",
		Latitude:  &lat,
		Longitude: &lon,
		Place:     "Moscow, Russia",
		UpdatedAt: "2026-12-24T20:00:00Z",
	}
	if !ov.Set("uuid-1", entry) {
		t.Fatal("Set reported no change for a new entry")
	}
	if !ov.Dirty() {
		t.Error("Dirty = false after Set")
	}
	if ov.Set("uuid-1", entry) {
		t.Error("Set reported a change for an identical entry")
	}

	if err := ov.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if ov.Dirty() {
		t.Error("Dirty = true after Save")
	}

	reloaded, err := LoadOverrides(path)
	if err != nil {
		t.Fatalf("LoadOverrides: %v", err)
	}
	got, ok := reloaded.Lookup("uuid-1")
	if !ok {
		t.Fatal("uuid-1 missing after reload")
	}
	if got.Timezone != "Europe/Moscow" || got.Source != "nominatim" || got.Place != "Moscow, Russia" {
		t.Errorf("entry = %+v", got)
	}
	if got.Latitude == nil || *got.Latitude != 55.75 {
		t.Errorf("Latitude = %v, want 55.75", got.Latitude)
	}
	if got.Longitude == nil || *got.Longitude != 37.62 {
		t.Errorf("Longitude = %v, want 37.62", got.Longitude)
	}
}

func TestOverridesSetRejectsUselessEntries(t *testing.T) {
	ov := NewOverrides()
	if ov.Set("", Override{Timezone: "Europe/Rome"}) {
		t.Error("Set accepted an empty UUID")
	}
	if ov.Set("uuid-1", Override{Timezone: ""}) {
		t.Error("Set accepted an entry without a timezone")
	}
	if ov.Len() != 0 {
		t.Errorf("Len = %d, want 0", ov.Len())
	}

	var nilOV *Overrides
	if nilOV.Set("uuid-1", Override{Timezone: "Europe/Rome"}) {
		t.Error("Set on a nil list accepted an entry")
	}
	if _, ok := nilOV.Lookup("uuid-1"); ok {
		t.Error("Lookup on a nil list returned an entry")
	}
	if nilOV.Len() != 0 {
		t.Errorf("Len on a nil list = %d, want 0", nilOV.Len())
	}
	if nilOV.Dirty() {
		t.Error("Dirty on a nil list = true, want false")
	}
}

func TestOverridesSaveIsStableAndSorted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "location_overrides.json")
	ov := NewOverrides()
	ov.Set("uuid-b", Override{Timezone: "Europe/Rome", Source: "manual"})
	ov.Set("uuid-a", Override{Timezone: "Europe/Paris", Source: "manual"})

	if err := ov.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	var doc struct {
		Version  int                 `json:"version"`
		Stations map[string]Override `json:"stations"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("saved file is not valid JSON: %v", err)
	}
	if doc.Version != OverridesVersion {
		t.Errorf("version = %d, want %d", doc.Version, OverridesVersion)
	}
	if len(doc.Stations) != 2 {
		t.Fatalf("stations = %d, want 2", len(doc.Stations))
	}
	if i, j := strings.Index(string(data), "uuid-a"), strings.Index(string(data), "uuid-b"); i > j {
		t.Errorf("keys are not sorted: uuid-a at %d, uuid-b at %d", i, j)
	}

	first := string(data)
	if err := ov.Save(path); err != nil {
		t.Fatalf("second Save: %v", err)
	}
	second, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(second) != first {
		t.Error("saving twice produced different bytes")
	}
}

func TestLoadOverridesRejectsInvalidJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "location_overrides.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if _, err := LoadOverrides(path); err == nil {
		t.Error("LoadOverrides accepted invalid JSON")
	}
}

func TestWriteFileAtomicLeavesNoTempFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "catalog.json")
	if err := WriteFileAtomic(path, []byte("{}")); err != nil {
		t.Fatalf("WriteFileAtomic: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "catalog.json" {
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Errorf("directory contains %v, want only catalog.json", names)
	}
	// Overwriting works too.
	if err := WriteFileAtomic(path, []byte(`{"a":1}`)); err != nil {
		t.Fatalf("second WriteFileAtomic: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(data) != `{"a":1}` {
		t.Errorf("content = %q", data)
	}
}
