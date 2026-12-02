package idgen

import "testing"

func TestNewIsValidAndUnique(t *testing.T) {
	seen := make(map[string]struct{})
	for range 1000 {
		id := New()
		if !Valid(id) {
			t.Fatalf("generated invalid id %q", id)
		}
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate id %q", id)
		}
		seen[id] = struct{}{}
	}
}

func TestValid(t *testing.T) {
	cases := map[string]bool{
		"3f2b8c1e-4a5d-4e6f-8a9b-0c1d2e3f4a5b": true,
		"3F2B8C1E-4A5D-4E6F-8A9B-0C1D2E3F4A5B": true,
		"":                                     false,
		"not-a-uuid":                           false,
		"3f2b8c1e04a5d-4e6f-8a9b-0c1d2e3f4a5b": false,
		"3f2b8c1e-4a5d-4e6f-8a9b-0c1d2e3f4a5g": false,
	}
	for in, want := range cases {
		if got := Valid(in); got != want {
			t.Errorf("Valid(%q) = %v, want %v", in, got, want)
		}
	}
}
