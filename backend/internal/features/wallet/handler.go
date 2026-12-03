package wallet

import (
	"errors"
	"log/slog"
	"net/http"

	"chuongpl/quan-ly-chi-tieu/internal/config"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

// userIDContextKey must match auth.CtxKeyUserID ("user_id") set by the
// JWT middleware. It is duplicated here as a plain string to avoid an
// import cycle: auth -> user -> wallet -> auth.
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

func (h *Handler) CreateWallet(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	var req CreateWalletRequest
	if err := c.Bind(&req); err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid request data")
	}
	if err := c.Validate(&req); err != nil {
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid request data")
	}

	resp, err := h.svc.Create(c.Request().Context(), userID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrWalletAlreadyExists):
			return pkg.JSONError(c, http.StatusConflict, pkg.CodeConflict, "wallet already exists")
		case errors.Is(err, ErrInvalidAmount):
			return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid amount")
		default:
			h.log.Error("create wallet failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONCreated(c, resp)
}

func (h *Handler) GetWallet(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	walletID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid wallet ID")
	}

	resp, err := h.svc.GetByID(c.Request().Context(), userID, walletID)
	if err != nil {
		switch {
		case errors.Is(err, ErrWalletNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "wallet not found")
		default:
			h.log.Error("get wallet failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) ListWallets(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	page := pkg.ParseIntQuery(c, "page", 1)
	pageSize := pkg.ParseIntQuery(c, "page_size", 20)
	if page < 1 {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "page must be >= 1")
	}
	if pageSize < 1 || pageSize > 100 {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "page_size must be between 1 and 100")
	}

	wallets, meta, err := h.svc.GetAllByUserID(c.Request().Context(), userID, page, pageSize)
	if err != nil {
		h.log.Error("list wallets failed", slog.String("error", err.Error()))
		return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
	}

	return pkg.JSONList(c, wallets, *meta)
}

func (h *Handler) UpdateWallet(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	walletID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid wallet ID")
	}

	var req UpdateWalletRequest
	if err := c.Bind(&req); err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid request data")
	}
	if err := c.Validate(&req); err != nil {
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid request data")
	}

	resp, err := h.svc.Update(c.Request().Context(), userID, walletID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrWalletNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "wallet not found")
		case errors.Is(err, ErrWalletAlreadyExists):
			return pkg.JSONError(c, http.StatusConflict, pkg.CodeConflict, "wallet already exists")
		case errors.Is(err, ErrWalletFrozen):
			return pkg.JSONError(c, http.StatusForbidden, pkg.CodeForbidden, "wallet is frozen")
		case errors.Is(err, ErrInvalidAmount):
			return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid amount")
		default:
			h.log.Error("update wallet failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) DeleteWallet(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	walletID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid wallet ID")
	}

	if err := h.svc.Delete(c.Request().Context(), userID, walletID); err != nil {
		switch {
		case errors.Is(err, ErrWalletNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "wallet not found")
		case errors.Is(err, ErrWalletFrozen):
			return pkg.JSONError(c, http.StatusForbidden, pkg.CodeForbidden, "wallet is frozen")
		default:
			h.log.Error("delete wallet failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, map[string]interface{}{"message": "wallet deleted successfully"})
}

func (h *Handler) Transfer(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	var req TransferWalletRequest
	if err := c.Bind(&req); err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid request data")
	}
	if err := c.Validate(&req); err != nil {
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid request data")
	}

	resp, err := h.svc.Transfer(c.Request().Context(), userID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrWalletNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "wallet not found")
		case errors.Is(err, ErrWalletFrozen):
			return pkg.JSONError(c, http.StatusForbidden, pkg.CodeForbidden, "wallet is frozen")
		case errors.Is(err, ErrInsufficientBalance):
			return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "insufficient balance")
		case errors.Is(err, ErrCurrencyMismatch):
			return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "currency mismatch between wallets")
		case errors.Is(err, ErrSameWallet), errors.Is(err, ErrInvalidAmount):
			return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, err.Error())
		default:
			h.log.Error("transfer failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) FreezeWallet(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	walletID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid wallet ID")
	}

	resp, err := h.svc.Freeze(c.Request().Context(), userID, walletID)
	if err != nil {
		switch {
		case errors.Is(err, ErrWalletNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "wallet not found")
		default:
			h.log.Error("freeze wallet failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) UnfreezeWallet(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	walletID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid wallet ID")
	}

	resp, err := h.svc.Unfreeze(c.Request().Context(), userID, walletID)
	if err != nil {
		switch {
		case errors.Is(err, ErrWalletNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "wallet not found")
		default:
			h.log.Error("unfreeze wallet failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) GetSummary(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	resp, err := h.svc.GetSummary(c.Request().Context(), userID)
	if err != nil {
		h.log.Error("get wallet summary failed", slog.String("error", err.Error()))
		return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
	}

	return pkg.JSONOK(c, resp)
}
