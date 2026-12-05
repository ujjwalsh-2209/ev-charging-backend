package stations

import "testing"

func TestBoundingBox(t *testing.T) {
	// Connaught Place, New Delhi
	const cpLat, cpLng = 28.6315, 77.2167
	box := NewBoundingBox(cpLat, cpLng, 10)

	tests := []struct {
		name   string
		lat    float64
		lng    float64
		inside bool
	}{
		{"same point", cpLat, cpLng, true},
		{"~5 km north (Civil Lines)", 28.6765, 77.2167, true},
		{"~50 km south (Faridabad/Palwal)", 28.18, 77.32, false},
		{"~1200 km south (Bengaluru)", 12.9716, 77.5946, false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := box.Contains(tc.lat, tc.lng); got != tc.inside {
				t.Fatalf("box.Contains(%f, %f) = %v, want %v (box=%+v)", tc.lat, tc.lng, got, tc.inside, box)
			}
		})
	}
}
