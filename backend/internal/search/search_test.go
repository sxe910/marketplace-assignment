package search

import (
	"reflect"
	"testing"
)

func TestHighlight(t *testing.T) {
	cases := []struct {
		name, query string
		want        [][2]int
	}{
		{"The Witcher 3: Wild Hunt", "witch", [][2]int{{4, 9}}},
		{"The Witcher 3: Wild Hunt", "wild hu", [][2]int{{15, 19}, {20, 22}}},
		{"Pokémon Scarlet", "pokem", [][2]int{{0, 5}}},
		{"The Witcher 3", "witcer", nil}, // typo: matched in SQL, nothing exact to bold
		{"Elden Ring", "", nil},
	}
	for _, c := range cases {
		if got := Highlight(c.name, c.query); !reflect.DeepEqual(got, c.want) {
			t.Errorf("Highlight(%q, %q) = %v, want %v", c.name, c.query, got, c.want)
		}
	}
}

func TestHighlightUsesUTF16Offsets(t *testing.T) {
	// "🎮" is 2 UTF-16 code units; JavaScript indexes strings by those.
	got := Highlight("🎮 Elden Ring", "ring")
	want := [][2]int{{9, 13}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestBaseTitle(t *testing.T) {
	cases := map[string]string{
		"The Witcher 3: Wild Hunt GOG.COM Key GLOBAL": "The Witcher 3: Wild Hunt",
		"Elden Ring Steam Key EUROPE":                 "Elden Ring",
		"Forza Horizon 5 Xbox Live Key NORTH AMERICA": "Forza Horizon 5",
		"Some Unrelated Name":                         "Some Unrelated Name",
	}
	for in, want := range cases {
		if got := BaseTitle(in); got != want {
			t.Errorf("BaseTitle(%q) = %q, want %q", in, got, want)
		}
	}
}
