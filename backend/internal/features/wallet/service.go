package wallet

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
	ErrWalletNotFound      = errors.New("wallet not found")
	ErrWalletAlreadyExists = errors.New("wallet already exists")
	ErrWalletFrozen        = errors.New("wallet is frozen")
	ErrInsufficientBalance = errors.New("insufficient balance")
	ErrSameWallet          = errors.New("cannot transfer to the same wallet")
	ErrCurrencyMismatch    = errors.New("currency mismatch between wallets")
	ErrInvalidAmount       = errors.New("invalid amount")
)

type Service interface {
	Create(ctx context.Context, userID uuid.UUID, req CreateWalletRequest) (*WalletResponse, error)
	GetByID(ctx context.Context, userID, walletID uuid.UUID) (*WalletResponse, error)
	GetAllByUserID(ctx context.Context, userID uuid.UUID, page, pageSize int) ([]*WalletResponse, *pkg.PaginationMeta, error)
	Update(ctx context.Context, userID, walletID uuid.UUID, req UpdateWalletRequest) (*WalletResponse, error)
	Delete(ctx context.Context, userID, walletID uuid.UUID) error
	Transfer(ctx context.Context, userID uuid.UUID, req TransferWalletRequest) (*TransferWalletResponse, error)
	Freeze(ctx context.Context, userID, walletID uuid.UUID) (*WalletResponse, error)
	Unfreeze(ctx context.Context, userID, walletID uuid.UUID) (*WalletResponse, error)
	GetSummary(ctx context.Context, userID uuid.UUID) (*WalletSummaryResponse, error)
}

type service struct {
	repo Repository
	cfg  *config.Config
	log  *slog.Logger
}

func NewService(repo Repository, cfg *config.Config, log *slog.Logger) Service {
	return &service{
		repo: repo,
		cfg:  cfg,
		log:  log,
	}
}

func toResponse(w *Wallet) *WalletResponse {
	return &WalletResponse{
		ID:           w.ID,
		Name:         w.Name,
		WalletType:   w.WalletType,
		Currency:     w.Currency,
		Amount:       w.Amount,
		Notification: w.Notification,
		IsDefault:    w.IsDefault,
		IsSummary:    w.IsSummary,
		Icon:         w.Icon,
		Description:  w.Description,
		IsFrozen:     w.IsFrozen,
		UserID:       w.UserID,
		CreatedAt:    w.CreatedAt,
		UpdatedAt:    w.UpdatedAt,
	}
}

func (s *service) Create(ctx context.Context, userID uuid.UUID, req CreateWalletRequest) (*WalletResponse, error) {
	if req.Amount < 0 {
		return nil, ErrInvalidAmount
	}

	existing, err := s.repo.GetByUserAndName(ctx, userID, req.Name)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	if existing != nil {
		return nil, ErrWalletAlreadyExists
	}

	wallet := &Wallet{
		Name:         req.Name,
		WalletType:   req.WalletType,
		Currency:     req.Currency,
		Amount:       req.Amount,
		Notification: req.Notification,
		IsSummary:    req.IsSummary,
		IsDefault:    req.IsDefault,
		Icon:         req.Icon,
		Description:  req.Description,
		UserID:       userID,
	}

	if req.IsDefault {
		err := s.repo.WithTx(ctx, func(txRepo Repository) error {
			if err := txRepo.ClearDefault(ctx, userID, uuid.Nil); err != nil {
				return err
			}
			if err := txRepo.Create(ctx, wallet); err != nil {
				if db.IsUniqueViolation(err) {
					return ErrWalletAlreadyExists
				}
				return err
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		return toResponse(wallet), nil
	}

	if err := s.repo.Create(ctx, wallet); err != nil {
		if db.IsUniqueViolation(err) {
			return nil, ErrWalletAlreadyExists
		}
		return nil, err
	}

	return toResponse(wallet), nil
}

func (s *service) GetByID(ctx context.Context, userID, walletID uuid.UUID) (*WalletResponse, error) {
	wallet, err := s.repo.GetByUserAndID(ctx, userID, walletID)
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return nil, ErrWalletNotFound
		default:
			return nil, err
		}
	}

	return toResponse(wallet), nil
}

func (s *service) GetAllByUserID(ctx context.Context, userID uuid.UUID, page, pageSize int) ([]*WalletResponse, *pkg.PaginationMeta, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	wallets, total, err := s.repo.GetAllByUserID(ctx, userID, offset, pageSize)
	if err != nil {
		return nil, nil, err
	}

	responses := make([]*WalletResponse, 0, len(wallets))
	for _, wallet := range wallets {
		responses = append(responses, toResponse(wallet))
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

func (s *service) Update(ctx context.Context, userID, walletID uuid.UUID, req UpdateWalletRequest) (*WalletResponse, error) {
	wallet, err := s.repo.GetByUserAndID(ctx, userID, walletID)
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return nil, ErrWalletNotFound
		default:
			return nil, err
		}
	}

	if wallet.IsFrozen {
		return nil, ErrWalletFrozen
	}

	if req.Name != nil && *req.Name != wallet.Name {
		existing, err := s.repo.GetByUserAndName(ctx, userID, *req.Name)
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
		if existing != nil && existing.ID != wallet.ID {
			return nil, ErrWalletAlreadyExists
		}
		wallet.Name = *req.Name
	}

	if req.WalletType != nil {
		wallet.WalletType = *req.WalletType
	}
	if req.Currency != nil {
		wallet.Currency = *req.Currency
	}
	if req.Amount != nil {
		if *req.Amount < 0 {
			return nil, ErrInvalidAmount
		}
		wallet.Amount = *req.Amount
	}
	if req.Notification != nil {
		wallet.Notification = *req.Notification
	}
	if req.IsSummary != nil {
		wallet.IsSummary = *req.IsSummary
	}
	if req.Icon != nil {
		wallet.Icon = *req.Icon
	}
	if req.Description != nil {
		wallet.Description = *req.Description
	}

	wantDefault := wallet.IsDefault
	if req.IsDefault != nil {
		wantDefault = *req.IsDefault
	}

	if wantDefault && !wallet.IsDefault {
		wallet.IsDefault = true
		err := s.repo.WithTx(ctx, func(txRepo Repository) error {
			if err := txRepo.ClearDefault(ctx, userID, wallet.ID); err != nil {
				return err
			}
			if err := txRepo.Update(ctx, wallet); err != nil {
				if db.IsUniqueViolation(err) {
					return ErrWalletAlreadyExists
				}
				return err
			}
			return nil
		})
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return nil, ErrWalletNotFound
			}
			return nil, err
		}
		return toResponse(wallet), nil
	}

	wallet.IsDefault = wantDefault
	if err := s.repo.Update(ctx, wallet); err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return nil, ErrWalletNotFound
		default:
			if db.IsUniqueViolation(err) {
				return nil, ErrWalletAlreadyExists
			}
			return nil, err
		}
	}

	return toResponse(wallet), nil
}

func (s *service) Delete(ctx context.Context, userID, walletID uuid.UUID) error {
	wallet, err := s.repo.GetByUserAndID(ctx, userID, walletID)
	if err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return ErrWalletNotFound
		default:
			return err
		}
	}

	if wallet.IsFrozen {
		return ErrWalletFrozen
	}

	if err := s.repo.DeleteByUserID(ctx, userID, walletID); err != nil {
		switch {
		case errors.Is(err, gorm.ErrRecordNotFound):
			return ErrWalletNotFound
		default:
			return err
		}
	}
	return nil
}

func (s *service) Transfer(ctx context.Context, userID uuid.UUID, req TransferWalletRequest) (*TransferWalletResponse, error) {
	if req.Amount <= 0 {
		return nil, ErrInvalidAmount
	}
	if req.FromWalletID == req.ToWalletID {
		return nil, ErrSameWallet
	}

	var fromResp, toResp *WalletResponse
	err := s.repo.WithTx(ctx, func(txRepo Repository) error {
		from, err := txRepo.GetByUserAndID(ctx, userID, req.FromWalletID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrWalletNotFound
			}
			return err
		}
		to, err := txRepo.GetByUserAndID(ctx, userID, req.ToWalletID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrWalletNotFound
			}
			return err
		}

		if from.IsFrozen || to.IsFrozen {
			return ErrWalletFrozen
		}
		if from.Currency != to.Currency {
			return ErrCurrencyMismatch
		}
		if from.Amount < req.Amount {
			return ErrInsufficientBalance
		}

		from.Amount -= req.Amount
		to.Amount += req.Amount

		if err := txRepo.Update(ctx, from); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrWalletNotFound
			}
			return err
		}
		if err := txRepo.Update(ctx, to); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrWalletNotFound
			}
			return err
		}

		fromResp = toResponse(from)
		toResp = toResponse(to)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return &TransferWalletResponse{FromWallet: fromResp, ToWallet: toResp}, nil
}

func (s *service) Freeze(ctx context.Context, userID, walletID uuid.UUID) (*WalletResponse, error) {
	wallet, err := s.repo.GetByUserAndID(ctx, userID, walletID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWalletNotFound
		}
		return nil, err
	}
	if wallet.IsFrozen {
		return toResponse(wallet), nil
	}
	wallet.IsFrozen = true
	if err := s.repo.Update(ctx, wallet); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWalletNotFound
		}
		return nil, err
	}
	return toResponse(wallet), nil
}

func (s *service) Unfreeze(ctx context.Context, userID, walletID uuid.UUID) (*WalletResponse, error) {
	wallet, err := s.repo.GetByUserAndID(ctx, userID, walletID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWalletNotFound
		}
		return nil, err
	}
	if !wallet.IsFrozen {
		return toResponse(wallet), nil
	}
	wallet.IsFrozen = false
	if err := s.repo.Update(ctx, wallet); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrWalletNotFound
		}
		return nil, err
	}
	return toResponse(wallet), nil
}

func (s *service) GetSummary(ctx context.Context, userID uuid.UUID) (*WalletSummaryResponse, error) {
	total, err := s.repo.CountByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}
	totals, err := s.repo.TotalsByCurrency(ctx, userID)
	if err != nil {
		return nil, err
	}
	if totals == nil {
		totals = map[string]int64{}
	}

	var defaultResp *WalletResponse
	def, err := s.repo.GetDefaultByUserID(ctx, userID)
	if err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, err
		}
	} else {
		defaultResp = toResponse(def)
	}

	return &WalletSummaryResponse{
		TotalWallets:     total,
		TotalsByCurrency: totals,
		DefaultWallet:    defaultResp,
	}, nil
}
