package wallet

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

func (r *repository) WithTx(ctx context.Context, fn func(repo Repository) error) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		txRepo := &repository{db: tx}
		return fn(txRepo)
	})
}

func (r *repository) Create(ctx context.Context, wallet *Wallet) error {
	return r.db.WithContext(ctx).Create(wallet).Error
}

func (r *repository) GetByUserAndID(ctx context.Context, userID, walletID uuid.UUID) (*Wallet, error) {
	var wallet Wallet
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", walletID, userID).First(&wallet).Error
	if err != nil {
		return nil, err
	}

	return &wallet, nil
}

func (r *repository) GetByUserAndName(ctx context.Context, userID uuid.UUID, name string) (*Wallet, error) {
	var wallet Wallet
	err := r.db.WithContext(ctx).Where("name = ? AND user_id = ? AND deleted_at IS NULL", name, userID).First(&wallet).Error
	if err != nil {
		return nil, err
	}

	return &wallet, nil
}

func (r *repository) GetAllByUserID(ctx context.Context, userID uuid.UUID, offset, limit int) ([]*Wallet, int64, error) {
	var wallets []*Wallet
	var total int64

	err := r.db.WithContext(ctx).Model(&Wallet{}).Where("user_id = ? AND deleted_at IS NULL", userID).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}

	err = r.db.WithContext(ctx).Model(&Wallet{}).
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Order("created_at DESC, id ASC").
		Offset(offset).Limit(limit).
		Find(&wallets).Error
	if err != nil {
		return nil, 0, err
	}

	return wallets, total, nil
}

func (r *repository) Update(ctx context.Context, wallet *Wallet) error {
	result := r.db.WithContext(ctx).
		Model(&Wallet{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", wallet.ID, wallet.UserID).
		Select("*").
		Updates(wallet)
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *repository) DeleteByUserID(ctx context.Context, userID, walletID uuid.UUID) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", walletID, userID).
		Delete(&Wallet{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *repository) ClearDefault(ctx context.Context, userID uuid.UUID, exceptID uuid.UUID) error {
	q := r.db.WithContext(ctx).Model(&Wallet{}).
		Where("user_id = ? AND is_default = TRUE AND deleted_at IS NULL", userID)
	if exceptID != uuid.Nil {
		q = q.Where("id <> ?", exceptID)
	}
	return q.Update("is_default", false).Error
}

func (r *repository) GetDefaultByUserID(ctx context.Context, userID uuid.UUID) (*Wallet, error) {
	var wallet Wallet
	err := r.db.WithContext(ctx).
		Where("user_id = ? AND is_default = TRUE AND deleted_at IS NULL", userID).
		First(&wallet).Error
	if err != nil {
		return nil, err
	}
	return &wallet, nil
}

func (r *repository) CountByUserID(ctx context.Context, userID uuid.UUID) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&Wallet{}).
		Where("user_id = ? AND deleted_at IS NULL", userID).
		Count(&total).Error
	return total, err
}

func (r *repository) TotalsByCurrency(ctx context.Context, userID uuid.UUID) (map[string]int64, error) {
	type row struct {
		Currency string
		Total    int64
	}
	var rows []row
	err := r.db.WithContext(ctx).Model(&Wallet{}).
		Select("currency, COALESCE(SUM(amount), 0) AS total").
		Where("user_id = ? AND is_summary = TRUE AND is_frozen = FALSE AND deleted_at IS NULL", userID).
		Group("currency").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(rows))
	for _, row := range rows {
		out[row.Currency] = row.Total
	}
	return out, nil
}
