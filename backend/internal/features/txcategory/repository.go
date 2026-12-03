package txcategory

import (
	"context"

	"github.com/google/uuid"
)

//go:generate mockery
type Repository interface {
	Create(ctx context.Context, category *Category) error
	GetByUserAndID(ctx context.Context, userID, categoryID uuid.UUID) (*Category, error)
	GetByUserParentAndName(ctx context.Context, userID uuid.UUID, parentID *uuid.UUID, name string) (*Category, error)
	GetAllByUserID(ctx context.Context, userID uuid.UUID, filter CategoryFilter, offset, limit int) ([]*Category, int64, error)
	GetAllActiveByUserID(ctx context.Context, userID uuid.UUID) ([]*Category, error)
	CountChildren(ctx context.Context, userID, categoryID uuid.UUID) (int64, error)
	Update(ctx context.Context, category *Category) error
	DeleteByUserID(ctx context.Context, userID, categoryID uuid.UUID) error
}
