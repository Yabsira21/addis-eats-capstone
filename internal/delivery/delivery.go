// Package delivery encodes served Addis Ababa delivery areas and integer santim fee rules.
package delivery

import "errors"

// FreeThresholdSantim is the subtotal (500.00 ETB) at or above which delivery is free.
const FreeThresholdSantim = 50000

// ErrUnservedArea is returned when an order specifies an unsupported delivery area.
var ErrUnservedArea = errors.New("delivery: unserved area")

var areaFees = map[string]int{
	"Bole":          4500,
	"Kirkos":        4000,
	"Yeka":          5000,
	"Arada":         4000,
	"Lideta":        4500,
	"Nifas Silk":    5500,
	"Kolfe Keranio": 6000,
	"Gulele":        5500,
	"Akaki Kality":  7000,
	"Lemi Kura":     6000,
}

// ServedAreas lists every supported Addis Ababa sub-city.
var ServedAreas = []string{
	"Bole",
	"Kirkos",
	"Yeka",
	"Arada",
	"Lideta",
	"Nifas Silk",
	"Kolfe Keranio",
	"Gulele",
	"Akaki Kality",
	"Lemi Kura",
}

// FeeSantim returns the delivery fee in integer santim for area and subtotalSantim.
func FeeSantim(area string, subtotalSantim int) (int, error) {
	fee, ok := areaFees[area]
	if !ok {
		return 0, ErrUnservedArea
	}
	if subtotalSantim >= FreeThresholdSantim {
		return 0, nil
	}
	return fee, nil
}
