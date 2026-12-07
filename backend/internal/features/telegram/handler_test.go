package telegram_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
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
	linkCodeFn     func(ctx context.Context, userID uuid.UUID) (string, error)
	accountFn      func(ctx context.Context, userID uuid.UUID) (*telegram.TelegramAccount, error)
	unlinkFn       func(ctx context.Context, userID uuid.UUID) error
	handleUpdateFn func(ctx context.Context, client telegram.BotClient, update telegram.Update) error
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
func (f *fakeSvc) HandleUpdate(ctx context.Context, client telegram.BotClient, update telegram.Update) error {
	return f.handleUpdateFn(ctx, client, update)
}

type fakeBotClient struct {
	telegram.BotClient
}

func (fakeBotClient) GetMe(_ context.Context) (int64, string, error)  { return 1, "moneybot", nil }
func (fakeBotClient) SetWebhook(_ context.Context, _, _ string) error { return nil }
func (fakeBotClient) DeleteWebhook(_ context.Context) error           { return nil }
func (fakeBotClient) GetWebhookInfo(_ context.Context) (*telegram.WebhookInfo, error) {
	return &telegram.WebhookInfo{}, nil
}
func (fakeBotClient) SendMessage(_ context.Context, _ int64, _ string) error { return nil }

type realValidator struct{ v *validator.Validate }

func (rv *realValidator) Validate(i any) error { return rv.v.Struct(i) }

func newTgTestServer(userID uuid.UUID, svc telegram.Service) *echo.Echo {
	return newTgTestServerWithSecret(userID, svc, "")
}

func newTgTestServerWithSecret(userID uuid.UUID, svc telegram.Service, secret string) *echo.Echo {
	e := echo.New()
	e.Validator = &realValidator{v: validator.New()}
	cfg := &config.Config{Environment: "test", TelegramWebhookSecret: secret}
	h := telegram.NewHandler(svc, fakeBotClient{}, cfg, slog.New(slog.NewJSONHandler(io.Discard, nil)))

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
	v1.POST("/telegram/webhook", h.Webhook)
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

func postWebhook(t *testing.T, e *echo.Echo, secret, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/telegram/webhook", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if secret != "" {
		req.Header.Set("X-Telegram-Bot-Api-Secret-Token", secret)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

const webhookUpdateJSON = `{"update_id":99,"message":{"message_id":1,"from":{"id":111,"username":"alice"},"chat":{"id":111},"text":"/wallets","date":1700000000}}`

func TestHandler_Webhook_ValidSecretForwardsUpdate(t *testing.T) {
	userID := uuid.New()
	var got telegram.Update
	svc := &fakeSvc{
		handleUpdateFn: func(_ context.Context, _ telegram.BotClient, u telegram.Update) error {
			got = u
			return nil
		},
	}
	e := newTgTestServerWithSecret(userID, svc, "s3cr3t")

	rec := postWebhook(t, e, "s3cr3t", webhookUpdateJSON)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, int64(99), got.UpdateID)
	require.Equal(t, "/wallets", got.Message.Text)
}

func TestHandler_Webhook_WrongSecretRejected(t *testing.T) {
	userID := uuid.New()
	called := false
	svc := &fakeSvc{
		handleUpdateFn: func(context.Context, telegram.BotClient, telegram.Update) error {
			called = true
			return nil
		},
	}
	e := newTgTestServerWithSecret(userID, svc, "s3cr3t")

	rec := postWebhook(t, e, "wrong", webhookUpdateJSON)
	require.Equal(t, http.StatusUnauthorized, rec.Code)
	require.False(t, called, "service must not run on bad secret")
}

func TestHandler_Webhook_NoSecretConfiguredAccepts(t *testing.T) {
	userID := uuid.New()
	called := false
	svc := &fakeSvc{
		handleUpdateFn: func(context.Context, telegram.BotClient, telegram.Update) error {
			called = true
			return nil
		},
	}
	e := newTgTestServer(userID, svc)

	rec := postWebhook(t, e, "", webhookUpdateJSON)
	require.Equal(t, http.StatusOK, rec.Code)
	require.True(t, called)
}

func TestHandler_Webhook_InvalidJSON(t *testing.T) {
	userID := uuid.New()
	svc := &fakeSvc{
		handleUpdateFn: func(context.Context, telegram.BotClient, telegram.Update) error { return nil },
	}
	e := newTgTestServerWithSecret(userID, svc, "s3cr3t")

	rec := postWebhook(t, e, "s3cr3t", "not json")
	require.Equal(t, http.StatusBadRequest, rec.Code)
}
