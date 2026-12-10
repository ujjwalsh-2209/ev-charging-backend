package auth

import "time"

const (
	RoleDriver   = "driver"
	RoleOperator = "operator"
	RoleAdmin    = "admin"
)

type User struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"`
	Phone        *string   `json:"phone,omitempty"`
	State        *string   `json:"state,omitempty"`
	Pincode      *string   `json:"pincode,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}
