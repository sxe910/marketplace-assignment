package homepage

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"eneba-marketplace/backend/internal/db"
	"eneba-marketplace/backend/internal/dbtest"
)

type stubProvider struct{ typ string }

func (s stubProvider) Type() string { return s.typ }
func (s stubProvider) Fetch(context.Context, json.RawMessage) (any, error) {
	return map[string]string{"from": s.typ}, nil
}

func TestLayoutFollowsTableAndSkipsUnknownTypes(t *testing.T) {
	tx := dbtest.Tx(t)
	ctx := context.Background()
	if _, err := tx.Exec(ctx, `DELETE FROM homepage_blocks`); err != nil { // rolled back after the test
		t.Fatal(err)
	}
	_, err := tx.Exec(ctx, `INSERT INTO homepage_blocks (position, type, title, enabled) VALUES
		(2, 'deals', 'Second', true),
		(1, 'banner', 'First', true),
		(3, 'quiz', 'No provider', true),
		(4, 'deals', 'Disabled', false)`)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandler(db.New(tx), NewRegistry(stubProvider{"banner"}, stubProvider{"deals"}),
		slog.New(slog.NewTextHandler(io.Discard, nil)))

	rec := httptest.NewRecorder()
	h.Layout(rec, httptest.NewRequest(http.MethodGet, "/api/homepage", nil))
	var body struct{ Blocks []BlockRef }
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, b := range body.Blocks {
		titles = append(titles, b.Title)
	}
	if len(titles) != 2 || titles[0] != "First" || titles[1] != "Second" {
		t.Fatalf("blocks %v, want [First Second]", titles)
	}
	if body.Blocks[0].Endpoint == "" {
		t.Fatal("block has no endpoint")
	}
}

func TestParseLimit(t *testing.T) {
	cases := []struct {
		cfg  string
		want int
	}{{``, 12}, {`{}`, 12}, {`{"limit": 5}`, 5}, {`{"limit": 500}`, 24}, {`{"limit": -1}`, 12}}
	for _, c := range cases {
		if got, err := parseLimit(json.RawMessage(c.cfg), 12, 24); err != nil || got != c.want {
			t.Errorf("parseLimit(%s) = %d, %v; want %d", c.cfg, got, err, c.want)
		}
	}
	if _, err := parseLimit(json.RawMessage(`{"limit": "x"}`), 12, 24); err == nil {
		t.Error("bad config accepted")
	}
}
