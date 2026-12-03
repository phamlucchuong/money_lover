package transaction

import (
	"context"
	"time"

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

func applyFilter(q *gorm.DB, filter TransactionFilter) *gorm.DB {
	if filter.WalletID != nil {
		q = q.Where("transactions.wallet_id = ?", *filter.WalletID)
	}
	if filter.CategoryID != nil {
		q = q.Where("transactions.category_id = ?", *filter.CategoryID)
	}
	if filter.Type != nil {
		q = q.Where("transaction_categories.type = ?", string(*filter.Type))
	}
	if filter.DateFrom != nil {
		q = q.Where("transactions.occurred_at >= ?", *filter.DateFrom)
	}
	if filter.DateTo != nil {
		q = q.Where("transactions.occurred_at <= ?", *filter.DateTo)
	}
	if filter.DebtStatus != nil {
		q = q.Where("transactions.debt_status = ?", string(*filter.DebtStatus))
	}
	if filter.ExcludeFromReport != nil {
		q = q.Where("transactions.exclude_from_report = ?", *filter.ExcludeFromReport)
	}
	if filter.Search != "" {
		q = q.Where("transactions.note ILIKE ?", "%"+filter.Search+"%")
	}
	return q
}

func (r *repository) Create(ctx context.Context, tx *Transaction) error {
	return r.db.WithContext(ctx).Create(tx).Error
}

func (r *repository) GetByUserAndID(ctx context.Context, userID, transactionID uuid.UUID) (*Transaction, error) {
	var tx Transaction
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ? AND deleted_at IS NULL", transactionID, userID).First(&tx).Error
	if err != nil {
		return nil, err
	}

	return &tx, nil
}

func (r *repository) GetAllByUserID(ctx context.Context, userID uuid.UUID, filter TransactionFilter, offset, limit int) ([]*Transaction, int64, error) {
	var transactions []*Transaction
	var total int64

	needsJoin := filter.Type != nil

	countQ := r.db.WithContext(ctx).Model(&Transaction{}).Where("transactions.user_id = ? AND transactions.deleted_at IS NULL", userID)
	listQ := r.db.WithContext(ctx).Model(&Transaction{}).Where("transactions.user_id = ? AND transactions.deleted_at IS NULL", userID)
	if needsJoin {
		countQ = countQ.Joins("JOIN transaction_categories ON transaction_categories.id = transactions.category_id")
		listQ = listQ.Joins("JOIN transaction_categories ON transaction_categories.id = transactions.category_id")
	}
	countQ = applyFilter(countQ, filter)
	listQ = applyFilter(listQ, filter)

	if err := countQ.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := listQ.Order("transactions.occurred_at DESC, transactions.id ASC").Offset(offset).Limit(limit).Find(&transactions).Error; err != nil {
		return nil, 0, err
	}

	return transactions, total, nil
}

func (r *repository) Update(ctx context.Context, tx *Transaction) error {
	result := r.db.WithContext(ctx).
		Model(&Transaction{}).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", tx.ID, tx.UserID).
		Select("*").
		Updates(tx)
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *repository) DeleteByUserID(ctx context.Context, userID, transactionID uuid.UUID) error {
	result := r.db.WithContext(ctx).
		Where("id = ? AND user_id = ? AND deleted_at IS NULL", transactionID, userID).
		Delete(&Transaction{})
	if result.Error != nil {
		return result.Error
	}

	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}

	return nil
}

func (r *repository) CountByCategoryID(ctx context.Context, userID, categoryID uuid.UUID) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&Transaction{}).
		Where("user_id = ? AND category_id = ? AND deleted_at IS NULL", userID, categoryID).
		Count(&total).Error
	return total, err
}

func (r *repository) CountByRelatedID(ctx context.Context, userID, relatedID uuid.UUID) (int64, error) {
	var total int64
	err := r.db.WithContext(ctx).Model(&Transaction{}).
		Where("user_id = ? AND related_transaction_id = ? AND deleted_at IS NULL", userID, relatedID).
		Count(&total).Error
	return total, err
}

func (r *repository) SummaryByUserID(ctx context.Context, userID uuid.UUID, walletID *uuid.UUID, from, to *time.Time) ([]SummaryItem, error) {
	var items []SummaryItem
	q := r.db.WithContext(ctx).Table("transactions").
		Select("CASE WHEN transaction_categories.type = 'DEBT' THEN transactions.debt_direction ELSE transaction_categories.type END AS type, wallets.currency AS currency, COALESCE(SUM(transactions.amount), 0) AS total, COUNT(*) AS count").
		Joins("JOIN transaction_categories ON transaction_categories.id = transactions.category_id").
		Joins("JOIN wallets ON wallets.id = transactions.wallet_id").
		Where("transactions.user_id = ? AND transactions.exclude_from_report = FALSE AND transactions.deleted_at IS NULL", userID)
	if walletID != nil {
		q = q.Where("transactions.wallet_id = ?", *walletID)
	}
	if from != nil {
		q = q.Where("transactions.occurred_at >= ?", *from)
	}
	if to != nil {
		q = q.Where("transactions.occurred_at <= ?", *to)
	}
	err := q.Group("1, wallets.currency").Scan(&items).Error
	if err != nil {
		return nil, err
	}

	return items, nil
}
