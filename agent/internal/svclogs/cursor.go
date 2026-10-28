package svclogs

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// CursorStore persists journal cursors and ACL byte offset.
type CursorStore struct {
	Path        string            `json:"-"`
	Journal     map[string]string `json:"journal"`
	ACLOffset   int64             `json:"acl_offset"`
	ACLIdentity string            `json:"acl_identity,omitempty"`
	inited      bool
}

func LoadCursorStore(path string) (*CursorStore, error) {
	st := &CursorStore{Path: path, Journal: map[string]string{}}
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return st, nil
		}
		return nil, err
	}
	if err := json.Unmarshal(b, st); err != nil {
		return nil, err
	}
	st.Path = path
	if st.Journal == nil {
		st.Journal = map[string]string{}
	}
	st.inited = true
	return st, nil
}

func (s *CursorStore) IsFirstBoot() bool {
	return s == nil || !s.inited || len(s.Journal) == 0
}

func (s *CursorStore) InitNow(units map[string]string) {
	if s.Journal == nil {
		s.Journal = map[string]string{}
	}
	for u := range units {
		if _, ok := s.Journal[u]; !ok {
			s.Journal[u] = CursorNow
		}
	}
	s.inited = true
}

func (s *CursorStore) Save() error {
	if s == nil || s.Path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}

// CommitCursors keeps the in-memory state unchanged if persistence fails.
// Callers serialize access with the collector/follow lifecycle.
func (s *CursorStore) CommitCursors(journal map[string]string, offset int64, identity string) error {
	if s == nil {
		return nil
	}
	next := *s
	next.Journal = copyMap(journal)
	next.ACLOffset = offset
	next.ACLIdentity = identity
	next.inited = true
	if err := next.Save(); err != nil {
		return err
	}
	s.Journal = next.Journal
	s.ACLOffset = next.ACLOffset
	s.ACLIdentity = next.ACLIdentity
	s.inited = true
	return nil
}

func (s *CursorStore) CommitACL(offset int64, identity string) error {
	if s == nil {
		return nil
	}
	if identity == "" {
		identity = s.ACLIdentity
	}
	return s.CommitCursors(s.Journal, offset, identity)
}
