package sessions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/ujjwalsh-2209/ev-charging-backend/internal/auth"
)

type stubService struct {
	startErr   error
	stopErr    error
	getErr     error
	listErr    error
	lastUser   int64
	lastConn   int64
	lastKey    string
	lastLimit  int
	lastStopID int64
}

func (s *stubService) Start(_ context.Context, userID, connectorID int64, key string) (*Session, error) {
	s.lastUser, s.lastConn, s.lastKey = userID, connectorID, key
	if s.startErr != nil {
		return nil, s.startErr
	}
	return &Session{ID: 1, UserID: userID, ConnectorID: connectorID, Status: StatusStarting}, nil
}

func (s *stubService) Stop(_ context.Context, userID, sessionID int64) (*Session, error) {
	s.lastUser, s.lastStopID = userID, sessionID
	if s.stopErr != nil {
		return nil, s.stopErr
	}
	return &Session{ID: sessionID, UserID: userID, Status: StatusStopping}, nil
}

func (s *stubService) Get(_ context.Context, userID, sessionID int64) (*Session, error) {
	s.lastUser = userID
	if s.getErr != nil {
		return nil, s.getErr
	}
	return &Session{ID: sessionID, UserID: userID, Status: StatusActive}, nil
}

func (s *stubService) List(_ context.Context, userID int64, limit int) ([]Session, error) {
	s.lastUser, s.lastLimit = userID, limit
	if s.listErr != nil {
		return nil, s.listErr
	}
	return []Session{}, nil
}

func newTestRouter(svc ServiceAPI) (*gin.Engine, string) {
	gin.SetMode(gin.TestMode)
	tokens := auth.NewTokenManager("handler-test-secret", time.Minute)
	token, _ := tokens.Generate(7, auth.RoleDriver)

	h := NewHandler(svc)
	r := gin.New()
	r.Use(auth.RequireAuth(tokens))
	r.POST("/sessions/start", h.Start)
	r.POST("/sessions/:id/stop", h.Stop)
	r.GET("/sessions/:id", h.Get)
	r.GET("/sessions", h.List)
	return r, token
}

func TestSessionHandlers(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		body       string
		key        string
		stub       *stubService
		want       int
		wantUser   int64
		wantConn   int64
		wantStopID int64
	}{
		{
			name:   "missing idempotency key",
			method: http.MethodPost,
			path:   "/sessions/start",
			body:   `{"connector_id":1}`,
			stub:   &stubService{},
			want:   http.StatusBadRequest,
		},
		{
			name:   "invalid body",
			method: http.MethodPost,
			path:   "/sessions/start",
			body:   `{}`,
			key:    "k1",
			stub:   &stubService{},
			want:   http.StatusBadRequest,
		},
		{
			name:     "connector busy",
			method:   http.MethodPost,
			path:     "/sessions/start",
			body:     `{"connector_id":1}`,
			key:      "k1",
			stub:     &stubService{startErr: ErrConnectorBusy},
			want:     http.StatusConflict,
			wantUser: 7,
			wantConn: 1,
		},
		{
			name:     "start accepted",
			method:   http.MethodPost,
			path:     "/sessions/start",
			body:     `{"connector_id":3}`,
			key:      "k2",
			stub:     &stubService{},
			want:     http.StatusAccepted,
			wantUser: 7,
			wantConn: 3,
		},
		{
			name:       "stop accepted",
			method:     http.MethodPost,
			path:       "/sessions/9/stop",
			stub:       &stubService{},
			want:       http.StatusAccepted,
			wantUser:   7,
			wantStopID: 9,
		},
		{
			name:   "stop invalid state",
			method: http.MethodPost,
			path:   "/sessions/9/stop",
			stub:   &stubService{stopErr: ErrInvalidState},
			want:   http.StatusConflict,
		},
		{
			name:     "get not found",
			method:   http.MethodGet,
			path:     "/sessions/99",
			stub:     &stubService{getErr: ErrNotFound},
			want:     http.StatusNotFound,
			wantUser: 7,
		},
		{
			name:   "list empty",
			method: http.MethodGet,
			path:   "/sessions?limit=5",
			stub:   &stubService{},
			want:   http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, token := newTestRouter(tc.stub)
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("Content-Type", "application/json")
			if tc.key != "" {
				req.Header.Set("Idempotency-Key", tc.key)
			}
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, req)

			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d (body: %s)", rec.Code, tc.want, rec.Body.String())
			}
			if tc.wantUser != 0 && tc.stub.lastUser != tc.wantUser {
				t.Fatalf("userID = %d, want %d", tc.stub.lastUser, tc.wantUser)
			}
			if tc.wantConn != 0 && tc.stub.lastConn != tc.wantConn {
				t.Fatalf("connectorID = %d, want %d", tc.stub.lastConn, tc.wantConn)
			}
			if tc.wantStopID != 0 && tc.stub.lastStopID != tc.wantStopID {
				t.Fatalf("sessionID = %d, want %d", tc.stub.lastStopID, tc.wantStopID)
			}
		})
	}
}
