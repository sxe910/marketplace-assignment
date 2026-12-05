package search

import "testing"

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"The Witcher 3: Wild Hunt":         "the witcher 3 wild hunt",
		"Baldur's Gate 3":                  "baldurs gate 3",
		"  Pokémon   ÉDITION  ":            "pokemon edition",
		"Clair Obscur: Expedition 33":      "clair obscur expedition 33",
		"Death Stranding - Director’s Cut": "death stranding directors cut",
		"":                                 "",
		"!!!":                              "",
	}
	for in, want := range cases {
		if got := Normalize(in); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", in, got, want)
		}
	}
}
