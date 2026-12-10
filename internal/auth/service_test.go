package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

type memUserStore struct {
	users  map[string]*User
	nextID int64
}

func newMemUserStore() *memUserStore {
	return &memUserStore{users: map[string]*User{}, nextID: 1}
}

func (m *memUserStore) Create(_ context.Context, name, email, passwordHash string) (*User, error) {
	if _, exists := m.users[email]; exists {
		return nil, ErrEmailTaken
	}
	u := &User{
		ID:           m.nextID,
		Name:         name,
		Email:        email,
		PasswordHash: passwordHash,
		Role:         RoleDriver,
		CreatedAt:    time.Now().UTC(),
	}
	m.nextID++
	m.users[email] = u
	return u, nil
}

func (m *memUserStore) GetByEmail(_ context.Context, email string) (*User, error) {
	u, ok := m.users[email]
	if !ok {
		return nil, ErrNotFound
	}
	return u, nil
}

func (m *memUserStore) GetByID(_ context.Context, id int64) (*User, error) {
	for _, u := range m.users {
		if u.ID == id {
			return u, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memUserStore) UpdateProfile(_ context.Context, id int64, in ProfileInput) (*User, error) {
	u, err := m.GetByID(context.Background(), id)
	if err != nil {
		return nil, err
	}
	if in.Name != nil {
		u.Name = *in.Name
	}
	if in.Phone != nil {
		u.Phone = in.Phone
	}
	if in.State != nil {
		u.State = in.State
	}
	if in.Pincode != nil {
		u.Pincode = in.Pincode
	}
	return u, nil
}

func TestServiceSignupAndLogin(t *testing.T) {
	store := newMemUserStore()
	tokens := NewTokenManager("unit-test-secret", time.Hour)
	svc := NewService(store, tokens)
	ctx := context.Background()

	u, err := svc.Signup(ctx, SignupInput{
		Name:     "  Asha Rao ",
		Email:    "  ASHA@Example.COM ",
		Password: "Password!1",
	})
	if err != nil {
		t.Fatalf("signup failed: %v", err)
	}
	if u.Email != "asha@example.com" || u.Name != "Asha Rao" {
		t.Fatalf("expected normalized user fields, got %+v", u)
	}
	if u.PasswordHash == "Password!1" {
		t.Fatal("password was stored in plaintext")
	}

	if _, err := svc.Signup(ctx, SignupInput{
		Name:     "Duplicate",
		Email:    "asha@example.com",
		Password: "Password!1",
	}); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("expected ErrEmailTaken, got %v", err)
	}

	tok, loggedIn, err := svc.Login(ctx, "Asha@example.com", "Password!1")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}
	if tok == "" || loggedIn.ID != u.ID {
		t.Fatalf("unexpected login result: tok=%q user=%+v", tok, loggedIn)
	}

	for _, tc := range []struct {
		name     string
		email    string
		password string
	}{
		{"wrong password", "asha@example.com", "wrong-pass"},
		{"unknown email", "nobody@example.com", "Password!1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := svc.Login(ctx, tc.email, tc.password); !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("expected ErrInvalidCredentials, got %v", err)
			}
		})
	}
}

func TestServiceUpdateIndianProfile(t *testing.T) {
	store := newMemUserStore()
	svc := NewService(store, NewTokenManager("unit-test-secret", time.Hour))
	u, err := svc.Signup(context.Background(), SignupInput{Name: "Asha Rao", Email: "asha@example.com", Password: "Password!1"})
	if err != nil {
		t.Fatal(err)
	}
	phone, state, pincode := "+91 98765 43210", " maharashtra ", "411001"
	u, err = svc.UpdateProfile(context.Background(), u.ID, ProfileInput{Phone: &phone, State: &state, Pincode: &pincode})
	if err != nil {
		t.Fatal(err)
	}
	if u.Phone == nil || *u.Phone != "+919876543210" || u.State == nil || *u.State != "Maharashtra" || u.Pincode == nil || *u.Pincode != "411001" {
		t.Fatalf("unexpected normalized profile: %+v", u)
	}

	badPhone := "12345"
	if _, err := svc.UpdateProfile(context.Background(), u.ID, ProfileInput{Phone: &badPhone}); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected invalid phone error, got %v", err)
	}
	badState := "California"
	if _, err := svc.UpdateProfile(context.Background(), u.ID, ProfileInput{State: &badState}); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("expected invalid state error, got %v", err)
	}
}
