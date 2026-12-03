package category_test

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
	"chuongpl/quan-ly-chi-tieu/internal/features/category"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/require"
)

type fakeService struct {
	category.Service
	createFn func(ctx context.Context, userID uuid.UUID, req category.CreateCategoryRequest) (*category.CategoryResponse, error)
	getFn    func(ctx context.Context, userID, categoryID uuid.UUID) (*category.CategoryResponse, error)
	listFn   func(ctx context.Context, userID uuid.UUID, filter category.CategoryFilter, page, pageSize int) ([]*category.CategoryResponse, *pkg.PaginationMeta, error)
	treeFn   func(ctx context.Context, userID uuid.UUID, t *category.CategoryType) ([]*category.CategoryResponse, error)
	updateFn func(ctx context.Context, userID, categoryID uuid.UUID, req category.UpdateCategoryRequest) (*category.CategoryResponse, error)
	deleteFn func(ctx context.Context, userID, categoryID uuid.UUID) error
}

func (f *fakeService) Create(ctx context.Context, userID uuid.UUID, req category.CreateCategoryRequest) (*category.CategoryResponse, error) {
	return f.createFn(ctx, userID, req)
}
func (f *fakeService) GetByID(ctx context.Context, userID, categoryID uuid.UUID) (*category.CategoryResponse, error) {
	return f.getFn(ctx, userID, categoryID)
}
func (f *fakeService) GetAllByUserID(ctx context.Context, userID uuid.UUID, filter category.CategoryFilter, page, pageSize int) ([]*category.CategoryResponse, *pkg.PaginationMeta, error) {
	return f.listFn(ctx, userID, filter, page, pageSize)
}
func (f *fakeService) GetTreeByUserID(ctx context.Context, userID uuid.UUID, t *category.CategoryType) ([]*category.CategoryResponse, error) {
	return f.treeFn(ctx, userID, t)
}
func (f *fakeService) Update(ctx context.Context, userID, categoryID uuid.UUID, req category.UpdateCategoryRequest) (*category.CategoryResponse, error) {
	return f.updateFn(ctx, userID, categoryID, req)
}
func (f *fakeService) Delete(ctx context.Context, userID, categoryID uuid.UUID) error {
	return f.deleteFn(ctx, userID, categoryID)
}

type realValidator struct{ v *validator.Validate }

func (rv *realValidator) Validate(i any) error { return rv.v.Struct(i) }

func newCategoryTestServer(userID uuid.UUID, svc category.Service) *echo.Echo {
	e := echo.New()
	e.Validator = &realValidator{v: validator.New()}
	h := category.NewHandler(svc, &config.Config{Environment: "test"}, slog.New(slog.NewJSONHandler(io.Discard, nil)))

	v1 := e.Group("/api/v1")
	g := v1.Group("/categories")
	g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			c.Set("user_id", userID.String())
			return next(c)
		}
	})
	g.POST("", h.CreateCategory)
	g.GET("/tree", h.GetCategoryTree)
	g.GET("", h.ListCategories)
	g.GET("/:id", h.GetCategory)
	g.PUT("/:id", h.UpdateCategory)
	g.DELETE("/:id", h.DeleteCategory)
	return e
}

func doCategoryJSON(t *testing.T, e *echo.Echo, method, path string, body any) *httptest.ResponseRecorder {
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

func TestHandler_CreateCategory_Success(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		createFn: func(_ context.Context, uid uuid.UUID, req category.CreateCategoryRequest) (*category.CategoryResponse, error) {
			require.Equal(t, userID, uid)
			return &category.CategoryResponse{ID: uuid.New(), Name: req.Name, Type: req.Type}, nil
		},
	}
	e := newCategoryTestServer(userID, svc)
	rec := doCategoryJSON(t, e, http.MethodPost, "/api/v1/categories", category.CreateCategoryRequest{
		Name: "Food", Type: category.CategoryTypeExpense,
	})
	require.Equal(t, http.StatusCreated, rec.Code)
}

func TestHandler_CreateCategory_InvalidParent(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		createFn: func(context.Context, uuid.UUID, category.CreateCategoryRequest) (*category.CategoryResponse, error) {
			return nil, category.ErrCategoryInvalidParent
		},
	}
	e := newCategoryTestServer(userID, svc)
	rec := doCategoryJSON(t, e, http.MethodPost, "/api/v1/categories", category.CreateCategoryRequest{
		Name: "Child", Type: category.CategoryTypeExpense, ParentID: &userID,
	})
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func TestHandler_Tree_Success(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		treeFn: func(context.Context, uuid.UUID, *category.CategoryType) ([]*category.CategoryResponse, error) {
			return []*category.CategoryResponse{{ID: uuid.New(), Name: "Food"}}, nil
		},
	}
	e := newCategoryTestServer(userID, svc)
	rec := doCategoryJSON(t, e, http.MethodGet, "/api/v1/categories/tree", nil)
	require.Equal(t, http.StatusOK, rec.Code)
}

func TestHandler_DeleteCategory_HasChildren(t *testing.T) {
	userID := uuid.New()
	svc := &fakeService{
		deleteFn: func(context.Context, uuid.UUID, uuid.UUID) error {
			return category.ErrCategoryHasChildren
		},
	}
	e := newCategoryTestServer(userID, svc)
	rec := doCategoryJSON(t, e, http.MethodDelete, "/api/v1/categories/"+uuid.NewString(), nil)
	require.Equal(t, http.StatusConflict, rec.Code)
}
