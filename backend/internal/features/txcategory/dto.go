package txcategory

import (
	"time"

	"github.com/google/uuid"
)

type CreateCategoryRequest struct {
	Name        string       `json:"name" validate:"required,min=2,max=255"`
	Type        CategoryType `json:"type" validate:"required,oneof=EXPENSE INCOME DEBT"`
	Icon        string       `json:"icon" validate:"omitempty,max=64"`
	Description string       `json:"description" validate:"omitempty,max=500"`
	ParentID    *uuid.UUID   `json:"parent_id"`
}

type UpdateCategoryRequest struct {
	Name        *string       `json:"name,omitempty" validate:"omitempty,min=2,max=255"`
	Type        *CategoryType `json:"type,omitempty" validate:"omitempty,oneof=EXPENSE INCOME DEBT"`
	Icon        *string       `json:"icon,omitempty" validate:"omitempty,max=64"`
	Description *string       `json:"description,omitempty" validate:"omitempty,max=500"`
	ParentID    *uuid.UUID    `json:"parent_id"`
	ClearParent bool          `json:"clear_parent"`
}

type CategoryResponse struct {
	ID          uuid.UUID           `json:"id"`
	Name        string              `json:"name"`
	Type        CategoryType        `json:"type"`
	Icon        string              `json:"icon"`
	Description string              `json:"description"`
	ParentID    *uuid.UUID          `json:"parent_id,omitempty"`
	UserID      uuid.UUID           `json:"user_id"`
	Children    []*CategoryResponse `json:"children,omitempty"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
}

type CategoryFilter struct {
	Type     *CategoryType
	ParentID *uuid.UUID
	RootOnly bool
}
