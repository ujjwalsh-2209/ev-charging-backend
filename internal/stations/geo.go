package stations

import "math"

type BoundingBox struct {
	MinLat, MaxLat, MinLng, MaxLng float64
}

func (b BoundingBox) Contains(lat, lng float64) bool {
	return lat >= b.MinLat && lat <= b.MaxLat && lng >= b.MinLng && lng <= b.MaxLng
}

// NewBoundingBox returns a lat/lng rectangle covering every point within radiusKm of (lat, lng).
// Assumes queries do not span the antimeridian.
func NewBoundingBox(lat, lng, radiusKm float64) BoundingBox {
	const kmPerDegree = 111.0
	latDelta := radiusKm / kmPerDegree
	lngDelta := 180.0
	if cosLat := math.Cos(lat * math.Pi / 180); cosLat > 0.01 {
		lngDelta = math.Min(180, radiusKm/(kmPerDegree*cosLat))
	}
	return BoundingBox{
		MinLat: lat - latDelta,
		MaxLat: lat + latDelta,
		MinLng: lng - lngDelta,
		MaxLng: lng + lngDelta,
	}
}
