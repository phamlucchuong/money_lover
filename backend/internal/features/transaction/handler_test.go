package transaction_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"chuongpl/quan-ly-chi-tieu/internal/config"
	"chuongpl/quan-ly-chi-tieu/internal/features/transaction"
	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"
	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

type fakeService struct {
	transaction.Service
	createFn  func(ctx context.Context, userID uuid.UUID, req transaction.CreateTransactionRequest) (*transaction.TransactionResponse, error)
	getFn     func(ctx context.Context, userID, transactionID uuid.UUID) (*transaction.TransactionResponse, error)
	listFn    func(ctx context.Context, userID uuid.UUID, filter transaction.TransactionFilter, page, pageSize int) ([]*transaction.TransactionResponse, *pkg.PaginationMeta, error)
	updateFn  func(ctx context.Context, userID, transactionID uuid.UUID, req transaction.UpdateTransactionRequest) (*transaction.TransactionResponse, error)
	deleteFn  func(ctx context.Context, userID, transactionID uuid.UUID) error
	summaryFn func(ctx context.Context, userID uuid.UUID, walletID *uuid.UUID, from, to *time.Time) (*transaction.SummaryResponse, error)
}

func (f *fakeService) Create(ctx context.Context, userID uuid.UUID, req transaction.CreateTransactionRequest) (*transaction.TransactionResponse, error) {
	return f.createFn(ctx, userID, req)
}
func (f *fakeService) GetByID(ctx context.Context, userID, transactionID uuid.UUID) (*transaction.TransactionResponse, error) {
	return f.getFn(ctx, userID, transactionID)
}
func (f *fakeService) GetAllByUserID(ctx context.Context, userID uuid.UUID, filter transaction.TransactionFilter, page, pageSize int) ([]*transaction.TransactionResponse, *pkg.PaginationMeta, error) {
	return f.listFn(ctx, userID, filter, page, pageSize)
}
func (f *fakeService) Update(ctx context.Context, userID, transactionID uuid.UUID, req transaction.UpdateTransactionRequest) (*transaction.TransactionResponse, error) {
	return f.updateFn(ctx, userID, transactionID, req)
}
func (f *fakeService) Delete(ctx context.Context, userID, transactionID uuid.UUID) error {
	return f.deleteFn(ctx, userID, transactionID)
}
func (f *fakeService) GetSummary(ctx context.Context, userID uuid.UUID, walletID *uuid.UUID, from, to *time.Time) (*transaction.SummaryResponse, error) {
	return f.summaryFn(ctx, userID, walletID, from, to)
}

type realValidator struct{ v *validator.Validate }

func (rv *realValidator) Validate(i any) error { return rv.v.Struct(i) }

func newTxTestServer(userID uuid.UUID, svc transaction.Service) *echo.Echo {
	e := echo.New()
	e.Validator = &realValidator{v: validator.New()}
	h := transaction.NewHandler(svc, &config.Config{Environment: "test"}, slog.New(slog.NewJSONHandler(io.Discard, nil)))

	v1 := e.Group("/api/v1")
	g := v1.Group("/transactions")
	g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", userID.String())
			return next(c)
		}
	})
	g.POST("", h.CreateTransaction)
	g.GET("/summary", h.GetSummary)
	g.GET("", h.ListTransactions)
	g.GET("/:id", h.GetTransaction)
	g.PUT("/:id", h.UpdateTransaction)
	g.DELETE("/:id", h.DeleteTransaction)
	return e
}

func doTxJSON(t *testing.T, e *echo.Echo, method, path string, body any) *httptest.ResponseRecorder {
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

func sampleCreateReq() transaction.CreateTransactionRequest {
	return transaction.CreateTransactionRequest{
		WalletID: uuid.New(), CategoryID: uuid.New(), Amount: 100,
	}
}

func TestHandler_CreateTransaction_Success(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		createFn: func(_ context.Context, uid uuid.UUID, req transaction.CreateTransactionRequest) (*transaction.TransactionResponse, error) {
			require.Equal(t, userID, uid)
			return &transaction.TransactionResponse{ID: uuid.New(), Amount: req.Amount, CategoryType: txcategory.CategoryTypeExpense}, nil
		},
	}
	e := newTxTestServer(userID, svc)
	rec := doTxJSON(t, e, http.MethodPost, "/api/v1/transactions", sampleCreateReq())
	require.Equal(t, http.StatusCreated, rec.Code)
}

func TestHandler_CreateTransaction_FrozenWallet(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		createFn: func(context.Context, uuid.UUID, transaction.CreateTransactionRequest) (*transaction.TransactionResponse, error) {
			return nil, wallet.ErrWalletFrozen
		},
	}
	e := newTxTestServer(userID, svc)
	rec := doTxJSON(t, e, http.MethodPost, "/api/v1/transactions", sampleCreateReq())
	require.Equal(t, http.StatusForbidden, rec.Code)
}

func TestHandler_CreateTransaction_InsufficientBalance(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		createFn: func(context.Context, uuid.UUID, transaction.CreateTransactionRequest) (*transaction.TransactionResponse, error) {
			return nil, wallet.ErrInsufficientBalance
		},
	}
	e := newTxTestServer(userID, svc)
	rec := doTxJSON(t, e, http.MethodPost, "/api/v1/transactions", sampleCreateReq())
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestHandler_GetTransaction_NotFound(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		getFn: func(context.Context, uuid.UUID, uuid.UUID) (*transaction.TransactionResponse, error) {
			return nil, transaction.ErrTransactionNotFound
		},
	}
	e := newTxTestServer(userID, svc)
	rec := doTxJSON(t, e, http.MethodGet, "/api/v1/transactions/"+uuid.NewString(), nil)
	require.Equal(t, http.StatusNotFound, rec.Code)
}

func TestHandler_DeleteTransaction_LoanHasCollections(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		deleteFn: func(context.Context, uuid.UUID, uuid.UUID) error {
			return transaction.ErrLoanHasCollections
		},
	}
	e := newTxTestServer(userID, svc)
	rec := doTxJSON(t, e, http.MethodDelete, "/api/v1/transactions/"+uuid.NewString(), nil)
	require.Equal(t, http.StatusConflict, rec.Code)
}

func TestHandler_Summary_Success(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		summaryFn: func(context.Context, uuid.UUID, *uuid.UUID, *time.Time, *time.Time) (*transaction.SummaryResponse, error) {
			return &transaction.SummaryResponse{NetByCurrency: map[string]int64{"VND": 100}}, nil
		},
	}
	e := newTxTestServer(userID, svc)
	rec := doTxJSON(t, e, http.MethodGet, "/api/v1/transactions/summary", nil)
	require.Equal(t, http.StatusOK, rec.Code)
}
