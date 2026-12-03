package txcategory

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

func (h *Handler) CreateCategory(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	var req CreateCategoryRequest
	if err := c.Bind(&req); err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid request data")
	}
	if err := c.Validate(&req); err != nil {
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid request data")
	}

	resp, err := h.svc.Create(c.Request().Context(), userID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrCategoryAlreadyExists):
			return pkg.JSONError(c, http.StatusConflict, pkg.CodeConflict, "category already exists")
		case errors.Is(err, ErrCategoryInvalidParent):
			return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid parent category")
		default:
			h.log.Error("create category failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONCreated(c, resp)
}

func (h *Handler) GetCategory(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	categoryID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid category ID")
	}

	resp, err := h.svc.GetByID(c.Request().Context(), userID, categoryID)
	if err != nil {
		switch {
		case errors.Is(err, ErrCategoryNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "category not found")
		default:
			h.log.Error("get category failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) ListCategories(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	filter, err := parseCategoryFilter(c)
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

	categories, meta, err := h.svc.GetAllByUserID(c.Request().Context(), userID, filter, page, pageSize)
	if err != nil {
		h.log.Error("list categories failed", slog.String("error", err.Error()))
		return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
	}

	return pkg.JSONList(c, categories, *meta)
}

func (h *Handler) GetCategoryTree(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}

	var categoryType *CategoryType
	if raw := c.QueryParam("type"); raw != "" {
		t := CategoryType(raw)
		switch t {
		case CategoryTypeExpense, CategoryTypeIncome, CategoryTypeDebt:
			categoryType = &t
		default:
			return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid category type")
		}
	}

	tree, err := h.svc.GetTreeByUserID(c.Request().Context(), userID, categoryType)
	if err != nil {
		h.log.Error("get category tree failed", slog.String("error", err.Error()))
		return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
	}

	return pkg.JSONOK(c, tree)
}

func (h *Handler) UpdateCategory(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	categoryID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid category ID")
	}

	var req UpdateCategoryRequest
	if err := c.Bind(&req); err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid request data")
	}
	if err := c.Validate(&req); err != nil {
		return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid request data")
	}

	resp, err := h.svc.Update(c.Request().Context(), userID, categoryID, req)
	if err != nil {
		switch {
		case errors.Is(err, ErrCategoryNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "category not found")
		case errors.Is(err, ErrCategoryAlreadyExists):
			return pkg.JSONError(c, http.StatusConflict, pkg.CodeConflict, "category already exists")
		case errors.Is(err, ErrCategoryInvalidParent):
			return pkg.JSONError(c, http.StatusUnprocessableEntity, pkg.CodeValidationError, "invalid parent category")
		case errors.Is(err, ErrCategoryHasChildren), errors.Is(err, ErrCategoryInUse):
			return pkg.JSONError(c, http.StatusConflict, pkg.CodeConflict, err.Error())
		default:
			h.log.Error("update category failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, resp)
}

func (h *Handler) DeleteCategory(c *echo.Context) error {
	userID, err := currentUserID(c)
	if err != nil {
		return pkg.JSONError(c, http.StatusUnauthorized, pkg.CodeUnauthorized, "unauthorized")
	}
	categoryID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return pkg.JSONError(c, http.StatusBadRequest, pkg.CodeBadRequest, "invalid category ID")
	}

	if err := h.svc.Delete(c.Request().Context(), userID, categoryID); err != nil {
		switch {
		case errors.Is(err, ErrCategoryNotFound):
			return pkg.JSONError(c, http.StatusNotFound, pkg.CodeNotFound, "category not found")
		case errors.Is(err, ErrCategoryHasChildren), errors.Is(err, ErrCategoryInUse):
			return pkg.JSONError(c, http.StatusConflict, pkg.CodeConflict, err.Error())
		default:
			h.log.Error("delete category failed", slog.String("error", err.Error()))
			return pkg.JSONError(c, http.StatusInternalServerError, pkg.CodeInternalServerError, "internal server error")
		}
	}

	return pkg.JSONOK(c, map[string]interface{}{"message": "category deleted successfully"})
}

func parseCategoryFilter(c *echo.Context) (CategoryFilter, error) {
	var filter CategoryFilter
	if raw := c.QueryParam("type"); raw != "" {
		t := CategoryType(raw)
		switch t {
		case CategoryTypeExpense, CategoryTypeIncome, CategoryTypeDebt:
			filter.Type = &t
		default:
			return filter, errors.New("invalid category type")
		}
	}
	if raw := c.QueryParam("parent_id"); raw != "" {
		parentID, err := uuid.Parse(raw)
		if err != nil {
			return filter, errors.New("invalid parent_id")
		}
		filter.ParentID = &parentID
	}
	if c.QueryParam("root_only") == "true" {
		filter.RootOnly = true
	}
	return filter, nil
}
