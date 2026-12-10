package validate

import "testing"

func TestSuggest(t *testing.T) {
	fields := []string{"replicas", "selector", "strategy", "template", "paused", "minReadySeconds"}
	tests := []struct {
		name       string
		candidates []string
		want       string
	}{
		{"replica", fields, "replicas"},
		{"Replicas", fields, "replicas"},
		{"selectr", fields, "selector"},
		{"tmeplate", fields, "template"}, // transposition
		{"minreadysecond", fields, "minReadySeconds"},
		{"zzzzzz", fields, ""},
		{"plate", fields, ""},           // distance 3
		{"pa", []string{"pb"}, ""},      // too short
		{"abc", []string{"abd"}, "abd"}, // 3 letters: distance 1
		{"abc", []string{"axy"}, ""},
		{"abcd", []string{"abxy"}, ""}, // 4 letters: at most 1
		{"abcde", []string{"abxye"}, "abxye"},
		{"spec", []string{"spek", "sped"}, "sped"}, // tie: first in sorted order
		{"name", nil, ""},
	}
	for _, tt := range tests {
		got, ok := Suggest(tt.name, tt.candidates)
		if got != tt.want || ok != (tt.want != "") {
			t.Errorf("Suggest(%q) = %q, %v; want %q", tt.name, got, ok, tt.want)
		}
	}
}

func TestDistance(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"", "", 0}, {"a", "", 1}, {"abc", "abc", 0}, {"abc", "acb", 1}, {"kitten", "sitting", 3}, {"ca", "abc", 3},
	}
	for _, tt := range tests {
		if got := distance(tt.a, tt.b); got != tt.want {
			t.Errorf("distance(%q, %q) = %d, want %d", tt.a, tt.b, got, tt.want)
		}
	}
}
