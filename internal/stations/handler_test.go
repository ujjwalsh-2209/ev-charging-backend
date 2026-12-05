package stations

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

type stubStationStore struct {
	lastParams SearchParams
	lastBox    BoundingBox
	summaries  []Summary
	station    *Station
	err        error
}

func (s *stubStationStore) Search(_ context.Context, p SearchParams, box BoundingBox) ([]Summary, error) {
	s.lastParams = p
	s.lastBox = box
	return s.summaries, s.err
}

func (s *stubStationStore) GetByID(_ context.Context, id int64) (*Station, error) {
	if s.err != nil {
		return nil, s.err
	}
	if s.station == nil || s.station.ID != id {
		return nil, ErrNotFound
	}
	return s.station, nil
}

func TestServiceSearchDefaultsAndCaps(t *testing.T) {
	store := &stubStationStore{summaries: []Summary{}}
	svc := NewService(store)

	if _, err := svc.Search(context.Background(), SearchParams{Lat: 28.61, Lng: 77.21}); err != nil {
		t.Fatal(err)
	}
	if store.lastParams.RadiusKm != 10 || store.lastParams.Limit != 20 {
		t.Fatalf("unexpected defaults: %+v", store.lastParams)
	}

	if _, err := svc.Search(context.Background(), SearchParams{Lat: 28.61, Lng: 77.21, RadiusKm: 500, Limit: 200}); err != nil {
		t.Fatal(err)
	}
	if store.lastParams.RadiusKm != 100 || store.lastParams.Limit != 50 {
		t.Fatalf("unexpected caps: %+v", store.lastParams)
	}
}

func TestStationHandlers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	store := &stubStationStore{
		summaries: []Summary{},
		station:   &Station{ID: 1, Name: "Hub CP", City: "New Delhi"},
	}
	h := NewHandler(NewService(store))

	r := gin.New()
	r.GET("/stations", h.Search)
	r.GET("/stations/:id", h.Get)

	tests := []struct {
		name string
		url  string
		want int
	}{
		{"missing lat", "/stations?lng=77.21", http.StatusBadRequest},
		{"bad lat", "/stations?lat=abc&lng=77.21", http.StatusBadRequest},
		{"bad connector", "/stations?lat=28.61&lng=77.21&connector_type=FOO", http.StatusBadRequest},
		{"valid search", "/stations?lat=28.61&lng=77.21&connector_type=CCS2", http.StatusOK},
		{"station found", "/stations/1", http.StatusOK},
		{"station missing", "/stations/999", http.StatusNotFound},
		{"bad station id", "/stations/abc", http.StatusBadRequest},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, tc.url, nil)
			r.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("GET %s = %d, want %d (body: %s)", tc.url, rec.Code, tc.want, rec.Body.String())
			}
			if tc.url == "/stations?lat=28.61&lng=77.21&connector_type=CCS2" {
				var body map[string][]Summary
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if body["stations"] == nil {
					t.Fatal("expected [] instead of null for empty stations slice")
				}
			}
		})
	}
}
