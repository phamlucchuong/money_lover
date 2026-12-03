package txcategory

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return &repository{
		db: db,
	}
}

func (r *repository) Create(ctx context.Context, category *Category) error {
	return r.db.WithContext(ctx).Create(category).Error
}

func (r *repository) GetByUserAndID(ctx context.Context, userID, categoryID uuid.UUID) (*Category, error) {
	var category Category
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", categoryID, userID).First(&category).Error
	if err != nil {
		return nil, err
	}

	return &category, nil
}

func (r *repository) GetByUserParentAndName(ctx context.Context, userID uuid.UUID, parentID *uuid.UUID, name string) (*Category, error) {
	var category Category
	q := r.db.WithContext(ctx).Where("user_id = ? AND name = ? AND deleted_at IS NULL", userID, name)
	if parentID == nil {
		q = q.Where("parent_id IS NULL")
	} else {
		q = q.Where("parent_id = ?", *parentID)
	}
	err := q.First(&category).Error
	if err != nil {
		return nil, err
	}

	return &category, nil
}

func (r *repository) GetAllByUserID(ctx context.Context, userID uuid.UUID, filter CategoryFilter, offset, limit int) ([]*Category, int64, error) {
	var categories []*Category
	var total int64

	base := func() *gorm.DB {
		q := r.db.WithContext(ctx).Model(&Category{}).Where("user_id = ? AND deleted_at IS NULL", userID)
		if filter.Type != nil {
			q = q.Where("type = ?", string(*filter.Type))
		}
		if filter.ParentID != nil {
			q = q.Where("parent_id = ?", *filter.ParentID)
		} else if filter.RootOnly {
			q = q.Where("parent_id IS NULL")
		}
		return q
	}

	if err := base().Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := base().Order("created_at ASC, id ASC").Offset(offset).Limit(limit).Find(&categories).Error; err != nil {
		return nil, 0, err
	}

	return categories, total, nil
}

func (r *repository) GetAllActiveByUserID(ctx context.Context, userID uuid.UUID) ([]*Category, error) {
	var categories []*Category
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Order("created_at ASC, id ASC").
		Find(&categories).Error
	if err != nil {
		return nil, err
	}

	return categories, nil
}

func (r *repository) CountChildren(ctx context.Context, userID, categoryID uuid.UUID) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&Category{}).
		Where("user_id = ? AND parent_id = ? AND deleted_at IS NULL", userID, categoryID).
		Count(&total).Error
	return total, err
}

func (r *repository) Update(ctx context.Context, category *Category) error {
	result := r.db.WithContext(ctx).
		Model(&Category{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", category.ID, category.UserID).
		Select("*").
		Updates(category)
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *repository) DeleteByUserID(ctx context.Context, userID, categoryID uuid.UUID) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", categoryID, userID).
		Delete(&Category{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}
