package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestCutUTF8(t *testing.T) {
	s := "Привет" // 2 bytes per letter
	for n := 0; n <= len(s); n++ {
		if got := cutUTF8(s, n); !utf8.ValidString(got) || len(got) > n {
			t.Fatalf("cutUTF8(%q, %d) = %q", s, n, got)
		}
	}
	if got := cutUTF8("abc", 10); got != "abc" {
		t.Fatalf("short string changed: %q", got)
	}
}

func TestContainsToken(t *testing.T) {
	cases := []struct {
		s, sub string
		want   bool
	}{
		{"Meter 192.168.1.34", "192.168.1.34", true},
		{"Meter 192.168.1.34", "192.168.1.3", false},
		{"Meter 192.168.1.3", "192.168.1.3", true},
		{"Meter 1.34 kitchen", "1.34", true},
		{"Meter 11.34", "1.34", false},
		{"anything", "", false},
	}
	for _, c := range cases {
		if got := containsToken(c.s, c.sub); got != c.want {
			t.Errorf("containsToken(%q, %q) = %v, want %v", c.s, c.sub, got, c.want)
		}
	}
}

func TestYamlScalarQuotesReservedWords(t *testing.T) {
	for _, w := range []string{"on", "Off", "YES", "null", "y"} {
		if got := yamlScalar(w); got == w {
			t.Errorf("%q left unquoted", w)
		}
	}
	if got := yamlScalar("Voltage"); got != "Voltage" {
		t.Errorf("plain word quoted: %s", got)
	}
}

func TestUniqueServiceIDs(t *testing.T) {
	list := []Service{{ID: "oh"}, {ID: "oh"}, {ID: ""}, {ID: ""}}
	uniqueServiceIDs(list)
	seen := map[string]bool{}
	for _, s := range list {
		if s.ID == "" || seen[s.ID] {
			t.Fatalf("ids not unique: %+v", list)
		}
		seen[s.ID] = true
	}
}

func TestIdent(t *testing.T) {
	cases := map[string]string{
		"Счётчик кухня": "Schetchik_kuhnya",
		"KRAFT 20A":     "KRAFT_20A",
		"--a--b--":      "a_b",
	}
	for in, want := range cases {
		if got := ident(in); got != want {
			t.Errorf("ident(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDownsampleKeepsExtremes(t *testing.T) {
	var d [][2]float64
	for i := 0; i < 1000; i++ {
		d = append(d, [2]float64{float64(i), 0})
	}
	d[500][1] = 99
	d[700][1] = -5
	out := downsample(d, 100)
	if len(out) > 102 {
		t.Fatalf("too many points: %d", len(out))
	}
	var hi, lo bool
	for _, p := range out {
		hi = hi || p[1] == 99
		lo = lo || p[1] == -5
	}
	if !hi || !lo {
		t.Fatal("spikes lost")
	}
}

func TestSubscribeTopics(t *testing.T) {
	cases := []struct {
		in   []string
		want string
	}{
		{nil, "#"},
		{[]string{" ", ""}, "#"},
		{[]string{"tele/#", " stat/# ", "tele/#"}, "tele/#,stat/#"},
		{[]string{"tele/#", "#"}, "#"},
	}
	for _, c := range cases {
		if got := strings.Join(subscribeTopics(c.in), ","); got != c.want {
			t.Errorf("subscribeTopics(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}
