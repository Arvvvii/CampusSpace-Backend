package model

import (
	"encoding/json"
	"time"
)

// APIResponseEnvelope adalah representasi response envelope standar yang netral terhadap Fiber.
type APIResponseEnvelope struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    any    `json:"data"`
	Errors  any    `json:"errors"`
}

// IdempotencyRecord merepresentasikan satu baris pada tabel idempotency_keys.
type IdempotencyRecord struct {
	ID             int64           `json:"id" db:"id"`
	UserID         int64           `json:"user_id" db:"user_id"`
	Endpoint       string          `json:"endpoint" db:"endpoint"`
	IdempotencyKey string          `json:"idempotency_key" db:"idempotency_key"`
	RequestHash    string          `json:"request_hash" db:"request_hash"`
	ResponseStatus *int            `json:"response_status" db:"response_status"`
	ResponseBody   json.RawMessage `json:"response_body" db:"response_body"`
	CreatedAt      time.Time       `json:"created_at" db:"created_at"`
	ExpiresAt      time.Time       `json:"expires_at" db:"expires_at"`
}

// IdempotencyInput membawa metadata header Idempotency-Key untuk proses penyimpanan di repository.
type IdempotencyInput struct {
	Key         string
	Endpoint    string
	RequestHash string
	TTL         time.Duration
}

// IdempotentBookingResult membedakan hasil booking baru vs replay response tersimpan.
type IdempotentBookingResult struct {
	Booking        *Booking
	Replayed       bool
	ResponseStatus int
	ResponseBody   json.RawMessage
}

