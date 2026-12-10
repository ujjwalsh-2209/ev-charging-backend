package auth

import (
	"errors"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type signupRequest struct {
	Name     string `json:"name" binding:"required,min=2,max=100"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=8,max=72"` // bcrypt caps input at 72 bytes
}

type loginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

type profileRequest struct {
	Name    *string `json:"name"`
	Phone   *string `json:"phone"`
	State   *string `json:"state"`
	Pincode *string `json:"pincode"`
}

func (h *Handler) Signup(c *gin.Context) {
	var req signupRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	user, err := h.svc.Signup(c.Request.Context(), SignupInput{
		Name:     req.Name,
		Email:    req.Email,
		Password: req.Password,
	})
	if err != nil {
		if errors.Is(err, ErrEmailTaken) {
			httpx.Error(c, http.StatusConflict, "EMAIL_TAKEN", "email already registered")
			return
		}
		slog.Error("signup failed", "error", err, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func (h *Handler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	token, user, err := h.svc.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpx.Error(c, http.StatusUnauthorized, "INVALID_CREDENTIALS", "email or password is incorrect")
			return
		}
		slog.Error("login failed", "error", err, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token, "user": user})
}

func (h *Handler) Me(c *gin.Context) {
	user, err := h.svc.GetUser(c.Request.Context(), UserID(c))
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "user not found")
			return
		}
		slog.Error("get user failed", "error", err, "request_id", c.GetString("request_id"))
		httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (h *Handler) UpdateProfile(c *gin.Context) {
	var req profileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		httpx.Error(c, http.StatusBadRequest, "INVALID_REQUEST", "invalid request body")
		return
	}
	user, err := h.svc.UpdateProfile(c.Request.Context(), UserID(c), ProfileInput{
		Name: req.Name, Phone: req.Phone, State: req.State, Pincode: req.Pincode,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalidProfile):
			httpx.Error(c, http.StatusBadRequest, "INVALID_PROFILE", err.Error())
		case errors.Is(err, ErrPhoneTaken):
			httpx.Error(c, http.StatusConflict, "PHONE_TAKEN", "phone already registered")
		case errors.Is(err, ErrNotFound):
			httpx.Error(c, http.StatusNotFound, "NOT_FOUND", "user not found")
		default:
			slog.Error("update profile failed", "error", err, "request_id", c.GetString("request_id"))
			httpx.Error(c, http.StatusInternalServerError, "INTERNAL", "something went wrong")
		}
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}
