package app

import "math"

func mathSin(v float64) float64 { return math.Sin(v) }
func cos(v float64) float64     { return math.Cos(v) }
func atan2sqrt(a float64) float64 {
	return math.Atan2(math.Sqrt(a), math.Sqrt(1-a))
}
