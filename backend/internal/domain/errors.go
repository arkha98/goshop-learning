package domain

import (
	"errors"
	"fmt"
)

// Sentinel errors allow callers to check error categories with errors.Is.
var (
	ErrNotFound         = errors.New("resource not found")
	ErrOutOfStock       = errors.New("insufficient stock")
	ErrInvalidInput     = errors.New("invalid input")
	ErrEmptyCart        = errors.New("cart is empty")
	ErrDuplicateID      = errors.New("duplicate identifier")
)

// NotFoundError wraps ErrNotFound with context about what resource was missing.
// Callers can inspect it with errors.As or match ErrNotFound with errors.Is.
type NotFoundError struct {
	Resource string
	ID       string
}

func (e *NotFoundError) Error() string {
	return fmt.Sprintf("%s %q not found", e.Resource, e.ID)
}

// Unwrap lets errors.Is(err, domain.ErrNotFound) return true.
func (e *NotFoundError) Unwrap() error {
	return ErrNotFound
}

// InsufficientStockError carries structured inventory details when a checkout fails.
type InsufficientStockError struct {
	ProductID   string
	ProductName string
	Requested   int
	Available   int
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf(
		"not enough stock for %s (%s): requested %d, available %d",
		e.ProductName, e.ProductID, e.Requested, e.Available,
	)
}

func (e *InsufficientStockError) Unwrap() error {
	return ErrOutOfStock
}

// ValidationError describes a field-level validation failure.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("validation failed on %s: %s", e.Field, e.Message)
}

func (e *ValidationError) Unwrap() error {
	return ErrInvalidInput
}
