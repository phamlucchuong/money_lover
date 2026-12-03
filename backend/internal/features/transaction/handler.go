package transaction

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"chuongpl/quan-ly-chi-tieu/internal/config"
	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"
	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

// userIDContextKey must match auth.CtxKeyUserID ("user_id") set by the
// JWT middleware. It is duplicated here as a plain string to avoid an
// import cycle.
const userIDContextKey = "user_id"

type Handler struct {
	svc Service
	cfg *config.Config
	log *slog.Logger
}

func NewHandler(svc Service, cfg *config.Config, log *slog.Logger) *Handler {
	return &Handler{
		svc: svc,
		cfg: cfg,
		log: log,
	}
}

func currentUserID(c *echo.Context) (uuid.UUID, error) {
	raw, _ := c.Get(userIDContextKey).(string)
	if raw == "" {
		return uuid.Nil, pkg.ErrUnauthorized
	}
	return uuid.Parse(raw)
}

func mapError(c *echo.Context, h *Handler, err error) error {
	switch {
	case errors.Is(err, ErrTransactionNotFound),
		errors.Is(err, wallet.ErrWalletNotFound),
		errors.Is(err, txcategory.ErrCategoryNotFound),
		errors.Is(err, ErrRelatedTransactionNotFound):
		return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, err.Error())
	case errors.Is(err, wallet.ErrWalletFrozen):
		return pkg.JSONError(c, http.StatusForbidden, pkg.CodeForbidden, "wallet is frozen")
	case errors.Is(err, wallet.ErrInsufficientBalance):
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "insufficient balance")
	case errors.Is(err, ErrLoanHasCollections):
		return pkg.JSONError(c, http.StatusConflict, pkg.CodeConflict, err.Error())
	case errors.Is(err, ErrLoanAlreadySettled),
		errors.Is(err, ErrRelatedMustBeLend),
		errors.Is(err, ErrInvalidDebtChange):
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, err.Error())
	case errors.Is(err, ErrInvalidAmount),
		errors.Is(err, ErrDebtDirectionRequired),
		errors.Is(err, ErrDebtFieldsNotAllowed),
		errors.Is(err, ErrTooManyAttachments),
		errors.Is(err, pkg.ErrInvalidInput):
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, err.Error())
	default:
		h.log.Error("transaction request failed", slog.String("error", err.Error()))
		return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
	}
}

func (h *Handler) CreateTransaction(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	var req CreateTransactionRequest
	if err := c.Bind(&req); err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid request data")
	}
	if err := c.Validate(&req); err != nil {
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid request data")
	}

	resp, err := h.svc.Create(c.Request().Context(), userID, req)
	if err != nil {
		return mapError(c, h, err)
	}

	return pkg.JSONCreated(c, resp)
}

func (h *Handler) GetTransaction(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	transactionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid transaction ID")
	}

	resp, err := h.svc.GetByID(c.Request().Context(), userID, transactionID)
	if err != nil {
		return mapError(c, h, err)
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) ListTransactions(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	filter, err := parseTransactionFilter(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, err.Error())
	}
	page := pkg.ParseIntQuery(c, "page", 1)
	pageSize := pkg.ParseIntQuery(c, "page_size", 20)
	if page < 1 {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "page must be >= 1")
	}
	if pageSize < 1 || pageSize > 100 {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "page_size must be between 1 and 100")
	}

	transactions, meta, err := h.svc.GetAllByUserID(c.Request().Context(), userID, filter, page, pageSize)
	if err != nil {
		return mapError(c, h, err)
	}

	return pkg.JSONList(c, transactions, *meta)
}

func (h *Handler) UpdateTransaction(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	transactionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid transaction ID")
	}

	var req UpdateTransactionRequest
	if err := c.Bind(&req); err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid request data")
	}
	if err := c.Validate(&req); err != nil {
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid request data")
	}

	resp, err := h.svc.Update(c.Request().Context(), userID, transactionID, req)
	if err != nil {
		return mapError(c, h, err)
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) DeleteTransaction(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	transactionID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid transaction ID")
	}

	if err := h.svc.Delete(c.Request().Context(), userID, transactionID); err != nil {
		return mapError(c, h, err)
	}

	return pkg.JSONOK(c, map[string]interface{}{"message": "transaction deleted successfully"})
}

func (h *Handler) GetSummary(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	var walletID *uuid.UUID
	if raw := c.QueryParam("wallet_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid wallet_id")
		}
		walletID = &id
	}
	from, to, err := parseTimeRange(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, err.Error())
	}

	resp, err := h.svc.GetSummary(c.Request().Context(), userID, walletID, from, to)
	if err != nil {
		return mapError(c, h, err)
	}

	return pkg.JSONOK(c, resp)
}

func parseTransactionFilter(c *echo.Context) (TransactionFilter, error) {
	var filter TransactionFilter
	if raw := c.QueryParam("wallet_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return filter, errors.New("invalid wallet_id")
		}
		filter.WalletID = &id
	}
	if raw := c.QueryParam("category_id"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return filter, errors.New("invalid category_id")
		}
		filter.CategoryID = &id
	}
	if raw := c.QueryParam("type"); raw != "" {
		t := txcategory.CategoryType(raw)
		switch t {
		case txcategory.CategoryTypeExpense, txcategory.CategoryTypeIncome, txcategory.CategoryTypeDebt:
			filter.Type = &t
		default:
			return filter, errors.New("invalid type")
		}
	}
	from, to, err := parseTimeRange(c)
	if err != nil {
		return filter, err
	}
	filter.DateFrom = from
	filter.DateTo = to
	if raw := c.QueryParam("debt_status"); raw != "" {
		s := DebtStatus(raw)
		switch s {
		case DebtStatusPending, DebtStatusCompleted:
			filter.DebtStatus = &s
		default:
			return filter, errors.New("invalid debt_status")
		}
	}
	if raw := c.QueryParam("exclude_from_report"); raw != "" {
		switch raw {
		case "true":
			b := true
			filter.ExcludeFromReport = &b
		case "false":
			b := false
			filter.ExcludeFromReport = &b
		default:
			return filter, errors.New("invalid exclude_from_report")
		}
	}
	filter.Search = c.QueryParam("search")
	return filter, nil
}

func parseTimeRange(c *echo.Context) (*time.Time, *time.Time, error) {
	var from, to *time.Time
	if raw := c.QueryParam("date_from"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, nil, errors.New("invalid date_from, expected RFC3339")
		}
		from = &t
	}
	if raw := c.QueryParam("date_to"); raw != "" {
		t, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return nil, nil, errors.New("invalid date_to, expected RFC3339")
		}
		to = &t
	}
	if from != nil && to != nil && from.After(*to) {
		return nil, nil, errors.New("date_from must be before date_to")
	}
	return from, to, nil
}
