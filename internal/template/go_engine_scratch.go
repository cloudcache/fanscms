package template

// go_engine_scratch.go — Hugo Scratch (per-template key-value store)
//
// Hugo themes use Scratch for cross-block local state that Go's html/template
// cannot express with pure variable assignments:
//
//	{{ $s := newScratch }}
//	{{ $s.Set "count" 0 }}
//	{{ range .Pages }}{{ $s.Add "count" 1 }}{{ end }}
//	Total: {{ $s.Get "count" }}
//
//	{{ $s.SetInMap "by_type" .Type . }}
//	{{ range $k, $v := $s.GetSortedMapValues "by_type" }}…{{ end }}
//
// Registration: registerBuiltinFuncs calls registerScratchFuncs (end of file).

import (
	"fmt"
	"reflect"
	"sort"
	"sync"
)

// ---------------------------------------------------------------------------
// ScratchPad
// ---------------------------------------------------------------------------

// ScratchPad is a Hugo-compatible thread-safe key-value store scoped to a
// single template render call.  Methods mirror Hugo's .Scratch API exactly so
// that imported Hugo themes work without modification.
type ScratchPad struct {
	mu     sync.RWMutex
	values map[string]interface{}
}

// newScratchPad creates an empty ScratchPad.  Exposed to templates as
// {{ newScratch }}.
func newScratchPad() *ScratchPad {
	return &ScratchPad{values: make(map[string]interface{})}
}

// Set stores value under key, replacing any existing value.
//
//	{{ $s.Set "key" "value" }}
func (s *ScratchPad) Set(key string, value interface{}) string {
	s.mu.Lock()
	s.values[key] = value
	s.mu.Unlock()
	return "" // templates expect a zero-string return from actions
}

// Get returns the value stored under key, or nil if absent.
//
//	{{ $v := $s.Get "key" }}
func (s *ScratchPad) Get(key string) interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values[key]
}

// Add performs a type-aware accumulation:
//
//   - int / float64 / int64 → numeric addition
//   - string               → string concatenation
//   - slice                → element appended to existing slice
//
// If the key is not yet set, the value is stored as-is (treating absent as
// the zero of its type).
//
//	{{ $s.Add "count" 1 }}
//	{{ $s.Add "buf"   "word " }}
func (s *ScratchPad) Add(key string, value interface{}) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.values[key]
	if !ok {
		s.values[key] = value
		return ""
	}

	switch ev := existing.(type) {
	case int:
		switch nv := value.(type) {
		case int:
			s.values[key] = ev + nv
		case int64:
			s.values[key] = int64(ev) + nv
		case float64:
			s.values[key] = float64(ev) + nv
		default:
			s.values[key] = fmt.Sprint(ev) + fmt.Sprint(nv)
		}
	case int64:
		switch nv := value.(type) {
		case int64:
			s.values[key] = ev + nv
		case int:
			s.values[key] = ev + int64(nv)
		case float64:
			s.values[key] = float64(ev) + nv
		default:
			s.values[key] = fmt.Sprint(ev) + fmt.Sprint(nv)
		}
	case float64:
		switch nv := value.(type) {
		case float64:
			s.values[key] = ev + nv
		case int:
			s.values[key] = ev + float64(nv)
		case int64:
			s.values[key] = ev + float64(nv)
		default:
			s.values[key] = fmt.Sprint(ev) + fmt.Sprint(nv)
		}
	case string:
		s.values[key] = ev + fmt.Sprint(value)
	default:
		// Slice accumulation: append value to the slice.
		rv := reflect.ValueOf(existing)
		if rv.Kind() == reflect.Slice {
			newSlice := reflect.Append(rv, reflect.ValueOf(value))
			s.values[key] = newSlice.Interface()
		} else {
			// Fallback: start a new []interface{} with both values.
			s.values[key] = []interface{}{existing, value}
		}
	}
	return ""
}

// Delete removes the value stored under key.
//
//	{{ $s.Delete "key" }}
func (s *ScratchPad) Delete(key string) string {
	s.mu.Lock()
	delete(s.values, key)
	s.mu.Unlock()
	return ""
}

// SetInMap stores value in a nested map under (key, mapKey).
// Creates the inner map on first use.
//
//	{{ $s.SetInMap "byType" .Type . }}
func (s *ScratchPad) SetInMap(key, mapKey string, value interface{}) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	existing, ok := s.values[key]
	if !ok {
		s.values[key] = map[string]interface{}{mapKey: value}
		return ""
	}
	m, ok := existing.(map[string]interface{})
	if !ok {
		m = make(map[string]interface{})
		s.values[key] = m
	}
	m[mapKey] = value
	return ""
}

// DeleteInMap removes mapKey from the nested map stored under key.
//
//	{{ $s.DeleteInMap "byType" "article" }}
func (s *ScratchPad) DeleteInMap(key, mapKey string) string {
	s.mu.Lock()
	defer s.mu.Unlock()

	if existing, ok := s.values[key]; ok {
		if m, ok := existing.(map[string]interface{}); ok {
			delete(m, mapKey)
		}
	}
	return ""
}

// GetSortedMapValues returns the values of the map stored under key, sorted by
// their map keys.  Returns nil when key is absent or not a map.
//
//	{{ range $s.GetSortedMapValues "byType" }}…{{ end }}
func (s *ScratchPad) GetSortedMapValues(key string) []interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()

	existing, ok := s.values[key]
	if !ok {
		return nil
	}
	m, ok := existing.(map[string]interface{})
	if !ok {
		return nil
	}

	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]interface{}, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}

// Values returns a copy of the full key-value map.
// Useful for debugging; templates can also range over it directly.
//
//	{{ range $k, $v := $s.Values }}…{{ end }}
func (s *ScratchPad) Values() map[string]interface{} {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := make(map[string]interface{}, len(s.values))
	for k, v := range s.values {
		cp[k] = v
	}
	return cp
}

// ---------------------------------------------------------------------------
// Registration
// ---------------------------------------------------------------------------

// registerScratchFuncs adds newScratch to the engine's FuncMap.
// Called from registerBuiltinFuncs.
func (e *GoEngine) registerScratchFuncs() {
	e.funcMap["newScratch"] = newScratchPad
	// Hugo also exposes this as "scratch" in some templates.
	e.funcMap["scratch"] = newScratchPad
}

// ---------------------------------------------------------------------------
// Test helper (exported for package-level tests)
// ---------------------------------------------------------------------------

// NewScratchForTest creates a ScratchPad for direct unit testing outside of
// a template context.  Not intended for production use.
func NewScratchForTest() *ScratchPad {
	return newScratchPad()
}
