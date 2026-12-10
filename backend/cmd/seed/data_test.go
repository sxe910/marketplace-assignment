package main

import (
	"strings"
	"testing"
)

// A cover keyed by a misspelled title would silently never be used.
func TestCoverURLsMatchTitles(t *testing.T) {
	titles := map[string]bool{}
	for _, ti := range append(append([]title{}, games...), dlcs...) {
		titles[ti.name] = true
	}
	for name, url := range coverURLs {
		if !titles[name] {
			t.Errorf("coverURLs has %q, which is not a game or DLC title", name)
		}
		if !strings.HasPrefix(url, "https://") {
			t.Errorf("cover for %q is not an https URL: %q", name, url)
		}
	}
}
