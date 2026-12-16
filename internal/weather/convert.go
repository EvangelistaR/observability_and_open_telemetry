package weather

import "math"

func round(v float64, places int) float64 {
	p := math.Pow(10, float64(places))
	return math.Round(v*p) / p
}

// Temperatures holds a temperature in the three supported scales.
type Temperatures struct {
	C float64
	F float64
	K float64
}

// Convert derives Fahrenheit and Kelvin from Celsius (F = C*1.8+32, K = C+273).
func Convert(c float64) Temperatures {
	return Temperatures{C: round(c, 1), F: round(c*1.8+32, 1), K: round(c+273, 2)}
}
