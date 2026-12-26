package config

import (
	"errors"
	"maps"
	"strings"
)

// Categories stores explicit overrides only. An empty value restores automatic classification.
type Categories map[string]string

// ApplyCategories commits once. Expected values let undo reject a stale edit
// without overwriting a newer categorization or partially reverting a group.
func (s *Store) ApplyCategories(changes, expected Categories) (Categories, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := Categories{}
	if len(changes) == 0 {
		return previous, nil
	}
	next := s.meta
	next.CategoryOverrides = maps.Clone(s.meta.CategoryOverrides)
	for id, value := range changes {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("无效项目")
		}
		old := s.meta.CategoryOverrides[id]
		if expected != nil {
			if want, ok := expected[id]; !ok || old != want {
				return nil, errors.New("归类已变更，无法撤销")
			}
		}
		previous[id] = old
		if value == "" || value == "auto" {
			delete(next.CategoryOverrides, id)
		} else {
			next.CategoryOverrides[id] = value
		}
	}
	if err := writeAtomicJSON(s.metaPath, next); err != nil {
		return nil, err
	}
	s.meta = next
	return previous, nil
}
