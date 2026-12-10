package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"golang.org/x/crypto/bcrypt"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/india"
)

const bcryptCost = 12

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrInvalidProfile     = errors.New("invalid profile")
)

// Precomputed dummy hash keeps unknown-email login timing close to valid-email checks.
var dummyHash = mustDummyHash()

func mustDummyHash() []byte {
	h, err := bcrypt.GenerateFromPassword([]byte("dummy-timing-guard"), bcryptCost)
	if err != nil {
		panic(err)
	}
	return h
}

type UserStore interface {
	Create(ctx context.Context, name, email, passwordHash string) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
	GetByID(ctx context.Context, id int64) (*User, error)
	UpdateProfile(ctx context.Context, id int64, in ProfileInput) (*User, error)
}

type Service struct {
	repo   UserStore
	tokens *TokenManager
}

func NewService(repo UserStore, tokens *TokenManager) *Service {
	return &Service{repo: repo, tokens: tokens}
}

type SignupInput struct {
	Name     string
	Email    string
	Password string
}

// ProfileInput uses pointers so PATCH /me updates only supplied fields.
// Indian profile fields are optional to keep existing clients compatible.
type ProfileInput struct {
	Name    *string
	Phone   *string
	State   *string
	Pincode *string
}

func (s *Service) UpdateProfile(ctx context.Context, id int64, in ProfileInput) (*User, error) {
	validated := ProfileInput{}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if len([]rune(name)) < 2 || len([]rune(name)) > 100 {
			return nil, fmt.Errorf("%w: name must be between 2 and 100 characters", ErrInvalidProfile)
		}
		validated.Name = &name
	}
	if in.Phone != nil {
		phone, err := india.NormalizePhone(*in.Phone)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidProfile, err)
		}
		if phone != "" {
			validated.Phone = &phone
		}
	}
	if in.State != nil && strings.TrimSpace(*in.State) != "" {
		state, _, ok := india.NormalizeState(*in.State)
		if !ok {
			return nil, fmt.Errorf("%w: state must be an Indian state or union territory", ErrInvalidProfile)
		}
		validated.State = &state
	}
	if in.Pincode != nil {
		pincode, err := india.ValidatePINCode(*in.Pincode)
		if err != nil {
			return nil, fmt.Errorf("%w: %v", ErrInvalidProfile, err)
		}
		if pincode != "" {
			validated.Pincode = &pincode
		}
	}
	return s.repo.UpdateProfile(ctx, id, validated)
}

func (s *Service) Signup(ctx context.Context, in SignupInput) (*User, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcryptCost)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}
	return s.repo.Create(ctx, strings.TrimSpace(in.Name), normalizeEmail(in.Email), string(hash))
}

func (s *Service) Login(ctx context.Context, email, password string) (string, *User, error) {
	user, err := s.repo.GetByEmail(ctx, normalizeEmail(email))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(password))
			return "", nil, ErrInvalidCredentials
		}
		return "", nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return "", nil, ErrInvalidCredentials
	}
	token, err := s.tokens.Generate(user.ID, user.Role)
	if err != nil {
		return "", nil, fmt.Errorf("generate token: %w", err)
	}
	return token, user, nil
}

func (s *Service) GetUser(ctx context.Context, id int64) (*User, error) {
	return s.repo.GetByID(ctx, id)
}

func normalizeEmail(e string) string {
	return strings.ToLower(strings.TrimSpace(e))
}
