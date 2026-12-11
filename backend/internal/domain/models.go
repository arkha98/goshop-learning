package domain

import (
	"fmt"
	"strings"
	"time"
)

// Money represents currency in integer cents to avoid floating-point rounding bugs.
// This demonstrates a defined type with custom methods.
type Money int64

// Format returns a human-readable USD price string, e.g. "$19.99".
// A value receiver is used because Money is a small scalar value.
func (m Money) Format() string {
	sign := ""
	cents := int64(m)
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s$%d.%02d", sign, cents/100, cents%100)
}

// Multiply scales Money by a quantity.
func (m Money) Multiply(qty int) Money {
	return Money(int64(m) * int64(qty))
}

// String implements fmt.Stringer so Money prints nicely with %s or %v.
func (m Money) String() string {
	return m.Format()
}

// OrderStatus represents the lifecycle state of an order using Go's iota enum idiom.
type OrderStatus int

const (
	StatusPending OrderStatus = iota
	StatusProcessing
	StatusConfirmed
	StatusCancelled
)

// String implements fmt.Stringer for readable status names.
func (s OrderStatus) String() string {
	switch s {
	case StatusPending:
		return "Pending"
	case StatusProcessing:
		return "Processing"
	case StatusConfirmed:
		return "Confirmed"
	case StatusCancelled:
		return "Cancelled"
	default:
		return "Unknown"
	}
}

// MarshalText lets encoding/json serialize OrderStatus as a readable string.
func (s OrderStatus) MarshalText() ([]byte, error) {
	return []byte(s.String()), nil
}

// UnmarshalText lets encoding/json deserialize OrderStatus from its string name.
func (s *OrderStatus) UnmarshalText(text []byte) error {
	switch strings.ToLower(strings.TrimSpace(string(text))) {
	case "pending":
		*s = StatusPending
	case "processing":
		*s = StatusProcessing
	case "confirmed":
		*s = StatusConfirmed
	case "cancelled":
		*s = StatusCancelled
	default:
		return &ValidationError{Field: "status", Message: fmt.Sprintf("unknown order status %q", string(text))}
	}
	return nil
}

// Auditable is designed to be embedded in other structs (composition over inheritance).
// Embedded fields and methods are promoted directly to the outer struct.
type Auditable struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Touch updates the UpdatedAt timestamp. It uses a pointer receiver to mutate state.
func (a *Auditable) Touch(now time.Time) {
	if a.CreatedAt.IsZero() {
		a.CreatedAt = now
	}
	a.UpdatedAt = now
}

// Product represents an item for sale in the catalog.
type Product struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Price       Money  `json:"price_cents"`
	Stock       int    `json:"stock"`
	ImageEmoji  string `json:"image_emoji"`
	Auditable          // Struct embedding: Product inherits CreatedAt, UpdatedAt, Touch()
}

// GetID satisfies the Identifiable constraint for generic repositories.
func (p Product) GetID() string { return p.ID }

// Validate checks domain invariants before saving or serving a product.
func (p Product) Validate() error {
	if strings.TrimSpace(p.ID) == "" {
		return &ValidationError{Field: "id", Message: "must not be empty"}
	}
	if strings.TrimSpace(p.Name) == "" {
		return &ValidationError{Field: "name", Message: "must not be empty"}
	}
	if p.Price < 0 {
		return &ValidationError{Field: "price", Message: "must not be negative"}
	}
	if p.Stock < 0 {
		return &ValidationError{Field: "stock", Message: "must not be negative"}
	}
	return nil
}

// CartItem represents a single product line inside a user's shopping cart.
type CartItem struct {
	ProductID string `json:"product_id"`
	Quantity  int    `json:"quantity"`
}

// CartView is a hydrated view model used by HTML templates and JSON responses.
type CartView struct {
	Items      []CartLineView `json:"items"`
	TotalItems int            `json:"total_items"`
	Subtotal   Money          `json:"subtotal_cents"`
}

// CartLineView pairs a CartItem with full Product details and computed line total.
type CartLineView struct {
	Product   Product `json:"product"`
	Quantity  int     `json:"quantity"`
	LineTotal Money   `json:"line_total_cents"`
}

// OrderItem captures a snapshot of a purchased product at checkout time.
type OrderItem struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	UnitPrice Money  `json:"unit_price_cents"`
	Quantity  int    `json:"quantity"`
}

// LineTotal computes the total cost for this order line.
func (oi OrderItem) LineTotal() Money {
	return oi.UnitPrice.Multiply(oi.Quantity)
}

// Order represents a completed checkout transaction.
type Order struct {
	ID           string      `json:"id"`
	CustomerName string      `json:"customer_name"`
	Email        string      `json:"email"`
	Items        []OrderItem `json:"items"`
	Total        Money       `json:"total_cents"`
	Status       OrderStatus `json:"status"`
	Auditable
}

// GetID satisfies the Identifiable constraint for generic repositories.
func (o Order) GetID() string { return o.ID }

// OrderEvent is published over channels when an order is created or changes state.
type OrderEvent struct {
	OrderID   string      `json:"order_id"`
	Status    OrderStatus `json:"status"`
	Message   string      `json:"message"`
	Timestamp time.Time   `json:"timestamp"`
}
