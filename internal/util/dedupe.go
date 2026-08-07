package util

type StringSet struct {
	m map[string]struct{}
}

func NewStringSet() *StringSet {
	return &StringSet{m: make(map[string]struct{}, 256)}
}

// Add returns true if the item was newly inserted.
func (s *StringSet) Add(v string) bool {
	if _, ok := s.m[v]; ok {
		return false
	}
	s.m[v] = struct{}{}
	return true
}

func (s *StringSet) Items() []string {
	out := make([]string, 0, len(s.m))
	for k := range s.m {
		out = append(out, k)
	}
	return out
}

func (s *StringSet) Len() int {
	return len(s.m)
}
