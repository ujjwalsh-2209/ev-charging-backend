package main

import "math"

// powerAt returns charging power in watts at t scaled seconds into a session.
func powerAt(maxW, t float64) float64 {
	const (
		rampSeconds  = 30.0
		taperStart   = 600.0
		taperSeconds = 300.0
	)
	if t <= 0 || maxW <= 0 {
		return 0
	}
	switch {
	case t < rampSeconds:
		return maxW * t / rampSeconds
	case t < taperStart:
		return maxW
	default:
		p := maxW * math.Exp(-(t-taperStart)/taperSeconds)
		return math.Max(p, maxW*0.1)
	}
}
