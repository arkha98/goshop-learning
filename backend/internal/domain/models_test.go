package domain_test

import (
	"errors"
	"testing"

	"goshop/internal/domain"
)

func TestMoneyFormat(t *testing.T) {
	tests := []struct {
		name  string
		money domain.Money
		want  string
	}{
		{name: "zero", money: 0, want: "$0.00"},
		{name: "cents only", money: 99, want: "$0.99"},
		{name: "dollars and cents", money: 1850, want: "$18.50"},
		{name: "negative", money: -250, want: "-$2.50"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.money.Format(); got != tc.want {
				t.Fatalf("Money(%d).Format() = %q, want %q", tc.money, got, tc.want)
			}
		})
	}
}

func TestOrderStatusString(t *testing.T) {
	tests := []struct {
		status domain.OrderStatus
		want   string
	}{
		{domain.StatusPending, "Pending"},
		{domain.StatusProcessing, "Processing"},
		{domain.StatusConfirmed, "Confirmed"},
		{domain.StatusCancelled, "Cancelled"},
		{domain.OrderStatus(99), "Unknown"},
	}

	for _, tc := range tests {
		if got := tc.status.String(); got != tc.want {
			t.Errorf("OrderStatus(%d).String() = %q, want %q", tc.status, got, tc.want)
		}
	}

	var parsed domain.OrderStatus
	if err := parsed.UnmarshalText([]byte("Confirmed")); err != nil || parsed != domain.StatusConfirmed {
		t.Fatalf("UnmarshalText(Confirmed) = (%v, %v), want StatusConfirmed", parsed, err)
	}
}

func TestProductValidateAndErrors(t *testing.T) {
	invalid := domain.Product{ID: "p1", Name: "", Price: 100, Stock: 1}
	err := invalid.Validate()
	if err == nil {
		t.Fatal("expected validation error, got nil")
	}

	if !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("expected errors.Is(err, ErrInvalidInput) to be true")
	}

	var valErr *domain.ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected *ValidationError, got %T", err)
	}
	if valErr.Field != "name" {
		t.Errorf("ValidationError.Field = %q, want %q", valErr.Field, "name")
	}
}
