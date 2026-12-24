// Package validator provides explicit, reflection-free field validation.
package validator

import (
	"regexp"
	"strings"
)

const (
	MaxOrderItems   = 50
	MaxItemQuantity = 20
	MaxDishPrice    = 500000
	DishPriceStep   = 25
)

var ethiopianMobileRX = regexp.MustCompile(`^0[79][0-9]{8}$`)

// Validator collects per-field validation errors.
type Validator struct {
	Errors map[string]string
}

// New returns an initialized Validator.
func New() *Validator {
	return &Validator{Errors: make(map[string]string)}
}

// Valid reports whether no validation errors have been recorded.
func (v *Validator) Valid() bool {
	return len(v.Errors) == 0
}

// AddError records an error for key if one is not already present.
func (v *Validator) AddError(key, message string) {
	if _, exists := v.Errors[key]; !exists {
		v.Errors[key] = message
	}
}

// Check records an error for key when ok is false.
func (v *Validator) Check(ok bool, key, message string) {
	if !ok {
		v.AddError(key, message)
	}
}

// In reports whether value is present in list.
func In[T comparable](value T, list ...T) bool {
	for _, item := range list {
		if value == item {
			return true
		}
	}
	return false
}

// Unique reports whether all values in slice are distinct.
func Unique[T comparable](values []T) bool {
	seen := make(map[T]struct{}, len(values))
	for _, v := range values {
		if _, ok := seen[v]; ok {
			return false
		}
		seen[v] = struct{}{}
	}
	return true
}

// NormalizeEthiopianPhone strips whitespace/hyphens and rewrites leading +251 to 0.
func NormalizeEthiopianPhone(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	if strings.HasPrefix(s, "+251") {
		s = "0" + strings.TrimPrefix(s, "+251")
	}
	return s
}

// ValidEthiopianPhone reports whether a normalized phone matches ^0[79][0-9]{8}$.
func ValidEthiopianPhone(phone string) bool {
	return ethiopianMobileRX.MatchString(phone)
}
