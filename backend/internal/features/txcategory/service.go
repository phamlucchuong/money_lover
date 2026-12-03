package txcategory

import (
	"context"
	"errors"
	"log/slog"
	"math"

	"chuongpl/quan-ly-chi-tieu/internal/config"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"
	"chuongpl/quan-ly-chi-tieu/internal/platform/db"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrCategoryNotFound      = errors.New("category not found")
	ErrCategoryAlreadyExists = errors.New("category already exists")
	ErrCategoryHasChildren   = errors.New("category has child categories")
	ErrCategoryInUse         = errors.New("category is used by transactions")
	ErrCategoryInvalidParent = errors.New("invalid parent category")
)

// TransactionUsageChecker reports whether a category is referenced by any
// active transaction. It is injected to avoid an import cycle between the
// category and transaction packages.
type TransactionUsageChecker func(ctx context.Context, userID, categoryID uuid.UUID) (bool, error)

type Service interface {
	Create(ctx context.Context, userID uuid.UUID, req CreateCategoryRequest) (*CategoryResponse, error)
	GetByID(ctx context.Context, userID, categoryID uuid.UUID) (*CategoryResponse, error)
	GetAllByUserID(ctx context.Context, userID uuid.UUID, filter CategoryFilter, page, pageSize int) ([]*CategoryResponse, *pkg.PaginationMeta, error)
	GetTreeByUserID(ctx context.Context, userID uuid.UUID, categoryType *CategoryType) ([]*CategoryResponse, error)
	Update(ctx context.Context, userID, categoryID uuid.UUID, req UpdateCategoryRequest) (*CategoryResponse, error)
	Delete(ctx context.Context, userID, categoryID uuid.UUID) error
}

type service struct {
	repo         Repository
	usageChecker TransactionUsageChecker
	cfg          *config.Config
	log          *slog.Logger
}

func NewService(repo Repository, usageChecker TransactionUsageChecker, cfg *config.Config, log *slog.Logger) Service {
	return &service{
		repo:         repo,
		usageChecker: usageChecker,
		cfg:          cfg,
		log:          log,
	}
}

func toResponse(c *Category) *CategoryResponse {
	return &CategoryResponse{
		ID:          c.ID,
		Name:        c.Name,
		Type:        c.Type,
		Icon:        c.Icon,
		Description: c.Description,
		ParentID:    c.ParentID,
		UserID:      c.UserID,
		CreatedAt:   c.CreatedAt,
		UpdatedAt:   c.UpdatedAt,
	}
}

// resolveParent validates the requested parent: it must exist, belong to
// the same user and share the same type (a child inherits its parent type).
func (s *service) resolveParent(ctx context.Context, userID uuid.UUID, categoryType CategoryType, parentID *uuid.UUID) (*Category, error) {
	if parentID == nil {
		return nil, nil
	}
	parent, err := s.repo.GetByUserAndID(ctx, userID, *parentID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCategoryInvalidParent
		}
		return nil, err
	}
	if parent.Type != categoryType {
		return nil, ErrCategoryInvalidParent
	}
	return parent, nil
}

// checkNoCycle walks up the ancestor chain of parentID to ensure categoryID
// never appears in it.
func (s *service) checkNoCycle(ctx context.Context, userID, categoryID uuid.UUID, parentID *uuid.UUID) error {
	seen := map[uuid.UUID]bool{categoryID: true}
	current := parentID
	for i := 0; i < 100 && current != nil; i++ {
		if seen[*current] {
			return ErrCategoryInvalidParent
		}
		seen[*current] = true
		parent, err := s.repo.GetByUserAndID(ctx, userID, *current)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrCategoryInvalidParent
			}
			return err
		}
		current = parent.ParentID
	}
	return nil
}

func (s *service) Create(ctx context.Context, userID uuid.UUID, req CreateCategoryRequest) (*CategoryResponse, error) {
	if _, err := s.resolveParent(ctx, userID, req.Type, req.ParentID); err != nil {
		return nil, err
	}

	existing, err := s.repo.GetByUserParentAndName(ctx, userID, req.ParentID, req.Name)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, ErrCategoryAlreadyExists
	}

	category := &Category{
		UserID:      userID,
		Name:        req.Name,
		Type:        req.Type,
		Icon:        req.Icon,
		Description: req.Description,
		ParentID:    req.ParentID,
	}

	if err := s.repo.Create(ctx, category); err != nil {
		if db.IsUniqueViolation(err) {
			return nil, ErrCategoryAlreadyExists
		}
		return nil, err
	}

	return toResponse(category), nil
}

func (s *service) GetByID(ctx context.Context, userID, categoryID uuid.UUID) (*CategoryResponse, error) {
	category, err := s.repo.GetByUserAndID(ctx, userID, categoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCategoryNotFound
		}
		return nil, err
	}

	return toResponse(category), nil
}

func (s *service) GetAllByUserID(ctx context.Context, userID uuid.UUID, filter CategoryFilter, page, pageSize int) ([]*CategoryResponse, *pkg.PaginationMeta, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	categories, total, err := s.repo.GetAllByUserID(ctx, userID, filter, offset, pageSize)
	if err != nil {
		return nil, nil, err
	}

	responses := make([]*CategoryResponse, 0, len(categories))
	for _, category := range categories {
		responses = append(responses, toResponse(category))
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(pageSize)))
	}

	meta := &pkg.PaginationMeta{
		Page:       page,
		PageSize:   pageSize,
		TotalItems: int(total),
		TotalPages: totalPages,
	}

	return responses, meta, nil
}

func (s *service) GetTreeByUserID(ctx context.Context, userID uuid.UUID, categoryType *CategoryType) ([]*CategoryResponse, error) {
	categories, err := s.repo.GetAllActiveByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	nodes := make(map[uuid.UUID]*CategoryResponse, len(categories))
	var roots []*CategoryResponse
	for _, category := range categories {
		if categoryType != nil && category.Type != *categoryType {
			continue
		}
		nodes[category.ID] = toResponse(category)
	}
	for _, category := range categories {
		node, ok := nodes[category.ID]
		if !ok {
			continue
		}
		if category.ParentID != nil {
			if parent, ok := nodes[*category.ParentID]; ok {
				parent.Children = append(parent.Children, node)
				continue
			}
		}
		roots = append(roots, node)
	}

	return roots, nil
}

func (s *service) Update(ctx context.Context, userID, categoryID uuid.UUID, req UpdateCategoryRequest) (*CategoryResponse, error) {
	category, err := s.repo.GetByUserAndID(ctx, userID, categoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCategoryNotFound
		}
		return nil, err
	}

	newType := category.Type
	if req.Type != nil {
		newType = *req.Type
	}

	newParentID := category.ParentID
	if req.ClearParent {
		newParentID = nil
	} else if req.ParentID != nil {
		if *req.ParentID == categoryID {
			return nil, ErrCategoryInvalidParent
		}
		newParentID = req.ParentID
	}

	if newParentID != nil {
		if err := s.checkNoCycle(ctx, userID, categoryID, newParentID); err != nil {
			return nil, err
		}
	}

	if _, err := s.resolveParent(ctx, userID, newType, newParentID); err != nil {
		return nil, err
	}

	if req.Name != nil && *req.Name != category.Name {
		existing, err := s.repo.GetByUserParentAndName(ctx, userID, newParentID, *req.Name)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if existing != nil && existing.ID != category.ID {
			return nil, ErrCategoryAlreadyExists
		}
		category.Name = *req.Name
	}

	if req.Type != nil && *req.Type != category.Type {
		children, err := s.repo.CountChildren(ctx, userID, categoryID)
		if err != nil {
			return nil, err
		}
		if children > 0 {
			return nil, ErrCategoryHasChildren
		}
		if s.usageChecker != nil {
			used, err := s.usageChecker(ctx, userID, categoryID)
			if err != nil {
				return nil, err
			}
			if used {
				return nil, ErrCategoryInUse
			}
		}
		category.Type = *req.Type
	}

	if req.Icon != nil {
		category.Icon = *req.Icon
	}
	if req.Description != nil {
		category.Description = *req.Description
	}
	category.ParentID = newParentID

	if err := s.repo.Update(ctx, category); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrCategoryNotFound
		}
		if db.IsUniqueViolation(err) {
			return nil, ErrCategoryAlreadyExists
		}
		return nil, err
	}

	return toResponse(category), nil
}

func (s *service) Delete(ctx context.Context, userID, categoryID uuid.UUID) error {
	if _, err := s.repo.GetByUserAndID(ctx, userID, categoryID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCategoryNotFound
		}
		return err
	}

	children, err := s.repo.CountChildren(ctx, userID, categoryID)
	if err != nil {
		return err
	}
	if children > 0 {
		return ErrCategoryHasChildren
	}

	if s.usageChecker != nil {
		used, err := s.usageChecker(ctx, userID, categoryID)
		if err != nil {
			return err
		}
		if used {
			return ErrCategoryInUse
		}
	}

	if err := s.repo.DeleteByUserID(ctx, userID, categoryID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrCategoryNotFound
		}
		return err
	}

	return nil
}
