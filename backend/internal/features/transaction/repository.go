package transaction

import (
	"context"
	"time"

	"github.com/google/uuid"
)

//go:generate mockery
type Repository interface {
	Create(ctx context.Context, tx *Transaction) error
	GetByUserAndID(ctx context.Context, userID, transactionID uuid.UUID) (*Transaction, error)
	GetAllByUserID(ctx context.Context, userID uuid.UUID, filter TransactionFilter, offset, limit int) ([]*Transaction, int64, error)
	Update(ctx context.Context, tx *Transaction) error
	DeleteByUserID(ctx context.Context, userID, transactionID uuid.UUID) error
	CountByCategoryID(ctx context.Context, userID, categoryID uuid.UUID) (int64, error)
	CountByRelatedID(ctx context.Context, userID, relatedID uuid.UUID) (int64, error)
	SummaryByUserID(ctx context.Context, userID uuid.UUID, walletID *uuid.UUID, from, to *time.Time) ([]SummaryItem, error)
}
