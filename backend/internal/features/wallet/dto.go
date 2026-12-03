package wallet

import (
	"time"

	"github.com/google/uuid"
)

type CreateWalletRequest struct {
	Name         string     `json:"name" validate:"required,min=3,max=255"`
	WalletType   WalletType `json:"type" validate:"required,oneof=CASH BANK E_WALLET PAYLATER CREDIT_CARD"`
	Currency     Currency   `json:"currency" validate:"required,oneof=VND USD EUR JPY GBP"`
	Amount       int64      `json:"amount" validate:"gte=0"`
	Notification bool       `json:"notification"`
	IsSummary    bool       `json:"is_summary"`
	IsDefault    bool       `json:"is_default"`
	Icon         string     `json:"icon" validate:"omitempty,max=64"`
	Description  string     `json:"description" validate:"omitempty,max=500"`
}

type UpdateWalletRequest struct {
	Name         *string     `json:"name,omitempty" validate:"omitempty,min=3,max=255"`
	WalletType   *WalletType `json:"type,omitempty" validate:"omitempty,oneof=CASH BANK E_WALLET PAYLATER CREDIT_CARD"`
	Currency     *Currency   `json:"currency,omitempty" validate:"omitempty,oneof=VND USD EUR JPY GBP"`
	Amount       *int64      `json:"amount,omitempty" validate:"omitempty,gte=0"`
	Notification *bool       `json:"notification,omitempty"`
	IsSummary    *bool       `json:"is_summary,omitempty"`
	IsDefault    *bool       `json:"is_default,omitempty"`
	Icon         *string     `json:"icon,omitempty" validate:"omitempty,max=64"`
	Description  *string     `json:"description,omitempty" validate:"omitempty,max=500"`
}

type TransferWalletRequest struct {
	FromWalletID uuid.UUID `json:"from_wallet_id" validate:"required"`
	ToWalletID   uuid.UUID `json:"to_wallet_id" validate:"required"`
	Amount       int64     `json:"amount" validate:"required,gt=0"`
}

type WalletResponse struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	WalletType   WalletType `json:"type"`
	Currency     Currency   `json:"currency"`
	Amount       int64      `json:"amount"`
	Notification bool       `json:"notification"`
	IsDefault    bool       `json:"is_default"`
	IsSummary    bool       `json:"is_summary"`
	Icon         string     `json:"icon"`
	Description  string     `json:"description"`
	IsFrozen     bool       `json:"is_frozen"`
	UserID       uuid.UUID  `json:"user_id"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

type TransferWalletResponse struct {
	FromWallet *WalletResponse `json:"from_wallet"`
	ToWallet   *WalletResponse `json:"to_wallet"`
}

type WalletSummaryResponse struct {
	TotalWallets     int64            `json:"total_wallets"`
	TotalsByCurrency map[string]int64 `json:"totals_by_currency"`
	DefaultWallet    *WalletResponse  `json:"default_wallet,omitempty"`
}
