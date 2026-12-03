package wallet

import (
	"context"

	"github.com/google/uuid"
)

//go:generate mockery
type Repository interface {
	WithTx(ctx context.Context, fn func(repo Repository) error) error
	Create(ctx context.Context, wallet *Wallet) error
	GetByUserAndID(ctx context.Context, userID, walletID uuid.UUID) (*Wallet, error)
	GetByUserAndName(ctx context.Context, userID uuid.UUID, name string) (*Wallet, error)
	GetAllByUserID(ctx context.Context, userID uuid.UUID, offset, limit int) ([]*Wallet, int64, error)
	Update(ctx context.Context, wallet *Wallet) error
	DeleteByUserID(ctx context.Context, userID, walletID uuid.UUID) error
	ClearDefault(ctx context.Context, userID uuid.UUID, exceptID uuid.UUID) error
	GetDefaultByUserID(ctx context.Context, userID uuid.UUID) (*Wallet, error)
	CountByUserID(ctx context.Context, userID uuid.UUID) (int64, error)
	TotalsByCurrency(ctx context.Context, userID uuid.UUID) (map[string]int64, error)
}
