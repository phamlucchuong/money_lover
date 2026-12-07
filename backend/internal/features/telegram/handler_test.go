package telegram_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"chuongpl/quan-ly-chi-tieu/internal/config"
	"chuongpl/quan-ly-chi-tieu/internal/features/telegram"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

type fakeSvc struct {
	telegram.Service
	linkCodeFn func(ctx context.Context, userID uuid.UUID) (string, error)
	accountFn  func(ctx context.Context, userID uuid.UUID) (*telegram.TelegramAccount, error)
	unlinkFn   func(ctx context.Context, userID uuid.UUID) error
}

func (f *fakeSvc) CreateLinkCode(ctx context.Context, userID uuid.UUID) (string, error) {
	return f.linkCodeFn(ctx, userID)
}
func (f *fakeSvc) GetAccount(ctx context.Context, userID uuid.UUID) (*telegram.TelegramAccount, error) {
	return f.accountFn(ctx, userID)
}
func (f *fakeSvc) UnlinkByUser(ctx context.Context, userID uuid.UUID) error {
	return f.unlinkFn(ctx, userID)
}

type realValidator struct{ v *validator.Validate }

func (rv *realValidator) Validate(i any) error { return rv.v.Struct(i) }

func newTgTestServer(userID uuid.UUID, svc telegram.Service) *echo.Echo {
	e := echo.New()
	e.Validator = &realValidator{v: validator.New()}
	h := telegram.NewHandler(svc, nil, &config.Config{Environment: "test"}, slog.New(slog.NewJSONHandler(io.Discard, nil)))

	v1 := e.Group("/api/v1")
	g := v1.Group("/telegram")
	g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", userID.String())
			return next(c)
		}
	})
	g.POST("/link-code", h.CreateLinkCode)
	g.GET("/account", h.GetAccount)
	g.DELETE("/account", h.Unlink)
	return e
}

func doTgJSON(t *testing.T, e *echo.Echo, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if method == http.MethodPost {
		raw, err := json.Marshal(map[string]string{})
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestHandler_CreateLinkCode(t *testing.T) {
	userID := uuid.New()
	svc := &fakeSvc{
		linkCodeFn: func(_ context.Context, uid uuid.UUID) (string, error) {
			require.Equal(t, userID, uid)
			return "123456", nil
		},
	}
	e := newTgTestServer(userID, svc)
	rec := doTgJSON(t, e, http.MethodPost, "/api/v1/telegram/link-code")
	require.Equal(t, http.StatusCreated, rec.Code)
	require.Contains(t, rec.Body.String(), "123456")
}

func TestHandler_GetAccount_Linked(t *testing.T) {
	userID := uuid.New()
	svc := &fakeSvc{
		accountFn: func(context.Context, uuid.UUID) (*telegram.TelegramAccount, error) {
			return &telegram.TelegramAccount{UserID: userID, TelegramID: 555, Username: "alice"}, nil
		},
	}
	e := newTgTestServer(userID, svc)
	rec := doTgJSON(t, e, http.MethodGet, "/api/v1/telegram/account")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "alice")
}

func TestHandler_GetAccount_NotLinked(t *testing.T) {
	userID := uuid.New()
	svc := &fakeSvc{
		accountFn: func(context.Context, uuid.UUID) (*telegram.TelegramAccount, error) {
			return nil, telegram.ErrTelegramNotLinked
		},
	}
	e := newTgTestServer(userID, svc)
	rec := doTgJSON(t, e, http.MethodGet, "/api/v1/telegram/account")
	require.Equal(t, http.StatusOK, rec.Code)
	require.Contains(t, rec.Body.String(), "false")
}

func TestHandler_Unlink_NotLinked(t *testing.T) {
	userID := uuid.New()
	svc := &fakeSvc{
		unlinkFn: func(context.Context, uuid.UUID) error {
			return telegram.ErrTelegramNotLinked
		},
	}
	e := newTgTestServer(userID, svc)
	rec := doTgJSON(t, e, http.MethodDelete, "/api/v1/telegram/account")
	require.Equal(t, http.StatusNotFound, rec.Code)
}
