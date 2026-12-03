package wallet_test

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
	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

type fakeService struct {
	createFn   func(ctx context.Context, userID uuid.UUID, req wallet.CreateWalletRequest) (*wallet.WalletResponse, error)
	getFn      func(ctx context.Context, userID, walletID uuid.UUID) (*wallet.WalletResponse, error)
	listFn     func(ctx context.Context, userID uuid.UUID, page, pageSize int) ([]*wallet.WalletResponse, *pkg.PaginationMeta, error)
	updateFn   func(ctx context.Context, userID, walletID uuid.UUID, req wallet.UpdateWalletRequest) (*wallet.WalletResponse, error)
	deleteFn   func(ctx context.Context, userID, walletID uuid.UUID) error
	transferFn func(ctx context.Context, userID uuid.UUID, req wallet.TransferWalletRequest) (*wallet.TransferWalletResponse, error)
	freezeFn   func(ctx context.Context, userID, walletID uuid.UUID) (*wallet.WalletResponse, error)
	unfreezeFn func(ctx context.Context, userID, walletID uuid.UUID) (*wallet.WalletResponse, error)
	summaryFn  func(ctx context.Context, userID uuid.UUID) (*wallet.WalletSummaryResponse, error)
}

func (f *fakeService) Create(ctx context.Context, userID uuid.UUID, req wallet.CreateWalletRequest) (*wallet.WalletResponse, error) {
	return f.createFn(ctx, userID, req)
}
func (f *fakeService) GetByID(ctx context.Context, userID, walletID uuid.UUID) (*wallet.WalletResponse, error) {
	return f.getFn(ctx, userID, walletID)
}
func (f *fakeService) GetAllByUserID(ctx context.Context, userID uuid.UUID, page, pageSize int) ([]*wallet.WalletResponse, *pkg.PaginationMeta, error) {
	return f.listFn(ctx, userID, page, pageSize)
}
func (f *fakeService) Update(ctx context.Context, userID, walletID uuid.UUID, req wallet.UpdateWalletRequest) (*wallet.WalletResponse, error) {
	return f.updateFn(ctx, userID, walletID, req)
}
func (f *fakeService) Delete(ctx context.Context, userID, walletID uuid.UUID) error {
	return f.deleteFn(ctx, userID, walletID)
}
func (f *fakeService) Transfer(ctx context.Context, userID uuid.UUID, req wallet.TransferWalletRequest) (*wallet.TransferWalletResponse, error) {
	return f.transferFn(ctx, userID, req)
}
func (f *fakeService) Freeze(ctx context.Context, userID, walletID uuid.UUID) (*wallet.WalletResponse, error) {
	return f.freezeFn(ctx, userID, walletID)
}
func (f *fakeService) Unfreeze(ctx context.Context, userID, walletID uuid.UUID) (*wallet.WalletResponse, error) {
	return f.unfreezeFn(ctx, userID, walletID)
}
func (f *fakeService) GetSummary(ctx context.Context, userID uuid.UUID) (*wallet.WalletSummaryResponse, error) {
	return f.summaryFn(ctx, userID)
}

type realValidator struct{ v *validator.Validate }

func (rv *realValidator) Validate(i any) error { return rv.v.Struct(i) }

func newWalletTestServer(userID uuid.UUID, svc wallet.Service) *echo.Echo {
	e := echo.New()
	e.Validator = &realValidator{v: validator.New()}
	h := wallet.NewHandler(svc, &config.Config{Environment: "test"}, slog.New(slog.NewJSONHandler(io.Discard, nil)))

	v1 := e.Group("/api/v1")
	g := v1.Group("/wallets")
	g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", userID.String())
			return next(c)
		}
	})
	g.POST("", h.CreateWallet)
	g.GET("/summary", h.GetSummary)
	g.POST("/transfer", h.Transfer)
	g.GET("", h.ListWallets)
	g.GET("/:id", h.GetWallet)
	g.PUT("/:id", h.UpdateWallet)
	g.DELETE("/:id", h.DeleteWallet)
	g.POST("/:id/freeze", h.FreezeWallet)
	g.POST("/:id/unfreeze", h.UnfreezeWallet)
	return e
}

func doWalletJSON(t *testing.T, e *echo.Echo, method, path string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		require.NoError(t, err)
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

func TestHandler_CreateWallet_Success(t *testing.T) {
	userID := uuid.New()
	walletID := uuid.New()
	svc := &fakeService{
		createFn: func(_ context.Context, uid uuid.UUID, req wallet.CreateWalletRequest) (*wallet.WalletResponse, error) {
			require.Equal(t, userID, uid)
			return &wallet.WalletResponse{ID: walletID, Name: req.Name, UserID: uid}, nil
		},
	}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodPost, "/api/v1/wallets", wallet.CreateWalletRequest{
		Name: "Cash", WalletType: wallet.WalletTypeCash, Currency: wallet.CurrencyVND,
	})
	require.Equal(t, http.StatusCreated, rec.Code)
}

func TestHandler_CreateWallet_Duplicate(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		createFn: func(context.Context, uuid.UUID, wallet.CreateWalletRequest) (*wallet.WalletResponse, error) {
			return nil, wallet.ErrWalletAlreadyExists
		},
	}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodPost, "/api/v1/wallets", wallet.CreateWalletRequest{
		Name: "Cash", WalletType: wallet.WalletTypeCash, Currency: wallet.CurrencyVND,
	})
	require.Equal(t, http.StatusConflict, rec.Code)
}

func TestHandler_CreateWallet_Validation(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodPost, "/api/v1/wallets", wallet.CreateWalletRequest{
		Name: "ab",
	})
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestHandler_GetWallet_NotFound(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		getFn: func(context.Context, uuid.UUID, uuid.UUID) (*wallet.WalletResponse, error) {
			return nil, wallet.ErrWalletNotFound
		},
	}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodGet, "/api/v1/wallets/"+uuid.NewString(), nil)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandler_GetWallet_BadUUID(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodGet, "/api/v1/wallets/not-a-uuid", nil)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestHandler_UpdateWallet_Frozen(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		updateFn: func(context.Context, uuid.UUID, uuid.UUID, wallet.UpdateWalletRequest) (*wallet.WalletResponse, error) {
			return nil, wallet.ErrWalletFrozen
		},
	}
	e := newWalletTestServer(userID, svc)
	name := "New"
	rec := doWalletJSON(t, e, http.MethodPut, "/api/v1/wallets/"+uuid.NewString(), wallet.UpdateWalletRequest{Name: &name})
	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestHandler_DeleteWallet_Success(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		deleteFn: func(context.Context, uuid.UUID, uuid.UUID) error { return nil },
	}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodDelete, "/api/v1/wallets/"+uuid.NewString(), nil)
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestHandler_Transfer_Insufficient(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		transferFn: func(context.Context, uuid.UUID, wallet.TransferWalletRequest) (*wallet.TransferWalletResponse, error) {
			return nil, wallet.ErrInsufficientBalance
		},
	}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodPost, "/api/v1/wallets/transfer", wallet.TransferWalletRequest{
		FromWalletID: uuid.New(), ToWalletID: uuid.New(), Amount: 100,
	})
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestHandler_Freeze_Success(t *testing.T) {
	userID, walletID := uuid.New(), uuid.New()
	svc := &fakeService{
		freezeFn: func(_ context.Context, uid, wid uuid.UUID) (*wallet.WalletResponse, error) {
			require.Equal(t, userID, uid)
			require.Equal(t, walletID, wid)
			return &wallet.WalletResponse{ID: wid, IsFrozen: true}, nil
		},
	}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodPost, "/api/v1/wallets/"+walletID.String()+"/freeze", nil)
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestHandler_Summary_Success(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		summaryFn: func(context.Context, uuid.UUID) (*wallet.WalletSummaryResponse, error) {
			return &wallet.WalletSummaryResponse{TotalWallets: 1, TotalsByCurrency: map[string]int64{"VND": 100}}, nil
		},
	}
	e := newWalletTestServer(userID, svc)
	rec := doWalletJSON(t, e, http.MethodGet, "/api/v1/wallets/summary", nil)
	require.Equal(t, http.StatusOK, rec.Code)
}
