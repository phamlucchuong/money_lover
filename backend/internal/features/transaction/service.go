package transaction

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"time"

	"chuongpl/quan-ly-chi-tieu/internal/config"
	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"
	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"
	"chuongpl/quan-ly-chi-tieu/internal/platform/db"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrTransactionNotFound        = errors.New("transaction not found")
	ErrInvalidAmount              = errors.New("invalid amount")
	ErrDebtDirectionRequired      = errors.New("debt direction is required for debt transactions")
	ErrDebtFieldsNotAllowed       = errors.New("debt fields are only allowed for debt transactions")
	ErrInvalidDebtChange          = errors.New("cannot change debt direction of a linked transaction")
	ErrLoanAlreadySettled         = errors.New("loan is already settled")
	ErrLoanHasCollections         = errors.New("loan has linked collections")
	ErrRelatedTransactionNotFound = errors.New("related transaction not found")
	ErrRelatedMustBeLend          = errors.New("related transaction must be an outstanding loan")
	ErrTooManyAttachments         = errors.New("too many attachments")
)

type Service interface {
	Create(ctx context.Context, userID uuid.UUID, req CreateTransactionRequest) (*TransactionResponse, error)
	GetByID(ctx context.Context, userID, transactionID uuid.UUID) (*TransactionResponse, error)
	GetAllByUserID(ctx context.Context, userID uuid.UUID, filter TransactionFilter, page, pageSize int) ([]*TransactionResponse, *pkg.PaginationMeta, error)
	Update(ctx context.Context, userID, transactionID uuid.UUID, req UpdateTransactionRequest) (*TransactionResponse, error)
	Delete(ctx context.Context, userID, transactionID uuid.UUID) error
	GetSummary(ctx context.Context, userID uuid.UUID, walletID *uuid.UUID, from, to *time.Time) (*SummaryResponse, error)
}

// TxRepos bundles the transaction-scoped repositories used inside a
// balance mutation. Production builds them from the *gorm.DB handed out
// by the unit of work; tests inject fakes.
type TxRepos struct {
	Transactions TransactionRepository
	Wallets      wallet.Repository
	Categories   txcategory.Repository
}

// TransactionRepository aliases Repository for use inside TxRepos.
type TransactionRepository = Repository

// TxRunner executes fn with transaction-scoped repositories.
type TxRunner interface {
	Do(ctx context.Context, fn func(repos TxRepos) error) error
}

type uowRunner struct {
	uow db.UnitOfWork
}

// NewUoWRunner adapts the shared GORM unit of work to TxRunner.
func NewUoWRunner(uow db.UnitOfWork) TxRunner {
	return &uowRunner{uow: uow}
}

func (r *uowRunner) Do(ctx context.Context, fn func(repos TxRepos) error) error {
	return r.uow.Do(ctx, func(tx *gorm.DB) error {
		return fn(TxRepos{
			Transactions: NewRepository(tx),
			Wallets:      wallet.NewRepository(tx),
			Categories:   txcategory.NewRepository(tx),
		})
	})
}

type service struct {
	repo         Repository
	walletRepo   wallet.Repository
	categoryRepo txcategory.Repository
	txRunner     TxRunner
	cfg          *config.Config
	log          *slog.Logger
}

func NewService(repo Repository, walletRepo wallet.Repository, categoryRepo txcategory.Repository, txRunner TxRunner, cfg *config.Config, log *slog.Logger) Service {
	return &service{
		repo:         repo,
		walletRepo:   walletRepo,
		categoryRepo: categoryRepo,
		txRunner:     txRunner,
		cfg:          cfg,
		log:          log,
	}
}

// effect returns the signed balance delta for a transaction.
func effect(categoryType txcategory.CategoryType, direction *DebtDirection, amount int64) int64 {
	switch categoryType {
	case txcategory.CategoryTypeIncome:
		return amount
	case txcategory.CategoryTypeDebt:
		if direction != nil && *direction == DebtDirectionCollect {
			return amount
		}
		return -amount
	default:
		return -amount
	}
}

func allowOverdraft(w *wallet.Wallet) bool {
	return w.WalletType == wallet.WalletTypeCreditCard || w.WalletType == wallet.WalletTypePaylater
}

// applyDelta loads the wallet through wRepo, checks the frozen state and
// overdraft rule, then persists the new balance.
func applyDelta(ctx context.Context, wRepo wallet.Repository, userID, walletID uuid.UUID, delta int64) (*wallet.Wallet, error) {
	w, err := wRepo.GetByUserAndID(ctx, userID, walletID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, wallet.ErrWalletNotFound
		}
		return nil, err
	}
	if w.IsFrozen {
		return nil, wallet.ErrWalletFrozen
	}
	newBalance := w.Amount + delta
	if newBalance < 0 && !allowOverdraft(w) {
		return nil, wallet.ErrInsufficientBalance
	}
	w.Amount = newBalance
	if err := wRepo.Update(ctx, w); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, wallet.ErrWalletNotFound
		}
		return nil, err
	}
	return w, nil
}

func validateAttachments(attachments []string) error {
	if len(attachments) > 10 {
		return ErrTooManyAttachments
	}
	for _, a := range attachments {
		if a == "" || len(a) > 2048 {
			return pkg.ErrInvalidInput
		}
	}
	return nil
}

func toResponse(tx *Transaction, categoryType txcategory.CategoryType) *TransactionResponse {
	attachments := []string(tx.Attachments)
	if attachments == nil {
		attachments = []string{}
	}
	return &TransactionResponse{
		ID:                   tx.ID,
		WalletID:             tx.WalletID,
		CategoryID:           tx.CategoryID,
		CategoryType:         categoryType,
		Amount:               tx.Amount,
		SignedAmount:         effect(categoryType, tx.DebtDirection, tx.Amount),
		Note:                 tx.Note,
		OccurredAt:           tx.OccurredAt,
		ExcludeFromReport:    tx.ExcludeFromReport,
		Attachments:          attachments,
		DebtDirection:        tx.DebtDirection,
		DebtStatus:           tx.DebtStatus,
		RelatedTransactionID: tx.RelatedTransactionID,
		UserID:               tx.UserID,
		CreatedAt:            tx.CreatedAt,
		UpdatedAt:            tx.UpdatedAt,
	}
}

func (s *service) loadCategory(ctx context.Context, userID, categoryID uuid.UUID) (*txcategory.Category, error) {
	c, err := s.categoryRepo.GetByUserAndID(ctx, userID, categoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, txcategory.ErrCategoryNotFound
		}
		return nil, err
	}
	return c, nil
}

// resolveRelated validates a related (original loan) transaction for a new
// collection: it must be an outstanding LEND of the same user.
func resolveRelated(ctx context.Context, repo Repository, catRepo txcategory.Repository, userID, relatedID uuid.UUID) (*Transaction, error) {
	related, err := repo.GetByUserAndID(ctx, userID, relatedID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrRelatedTransactionNotFound
		}
		return nil, err
	}
	cat, err := catRepo.GetByUserAndID(ctx, userID, related.CategoryID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, txcategory.ErrCategoryNotFound
		}
		return nil, err
	}
	if cat.Type != txcategory.CategoryTypeDebt || related.DebtDirection == nil || *related.DebtDirection != DebtDirectionLend {
		return nil, ErrRelatedMustBeLend
	}
	if related.DebtStatus == DebtStatusCompleted {
		return nil, ErrLoanAlreadySettled
	}
	return related, nil
}

func (s *service) Create(ctx context.Context, userID uuid.UUID, req CreateTransactionRequest) (*TransactionResponse, error) {
	if req.Amount <= 0 {
		return nil, ErrInvalidAmount
	}
	if err := validateAttachments(req.Attachments); err != nil {
		return nil, err
	}

	w, err := s.walletRepo.GetByUserAndID(ctx, userID, req.WalletID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, wallet.ErrWalletNotFound
		}
		return nil, err
	}
	if w.IsFrozen {
		return nil, wallet.ErrWalletFrozen
	}

	cat, err := s.loadCategory(ctx, userID, req.CategoryID)
	if err != nil {
		return nil, err
	}

	var direction *DebtDirection
	status := DebtStatusCompleted
	if cat.Type == txcategory.CategoryTypeDebt {
		if req.DebtDirection == nil {
			return nil, ErrDebtDirectionRequired
		}
		d := *req.DebtDirection
		direction = &d
		if req.DebtStatus != nil {
			status = *req.DebtStatus
		} else if d == DebtDirectionLend {
			status = DebtStatusPending
		}
	} else {
		if req.DebtDirection != nil || req.DebtStatus != nil || req.RelatedTransactionID != nil {
			return nil, ErrDebtFieldsNotAllowed
		}
	}

	if req.RelatedTransactionID != nil {
		if direction == nil || *direction != DebtDirectionCollect {
			return nil, ErrDebtFieldsNotAllowed
		}
		if *req.RelatedTransactionID == uuid.Nil {
			return nil, ErrRelatedTransactionNotFound
		}
		if _, err := resolveRelated(ctx, s.repo, s.categoryRepo, userID, *req.RelatedTransactionID); err != nil {
			return nil, err
		}
	}

	tx := &Transaction{
		UserID:               userID,
		WalletID:             req.WalletID,
		CategoryID:           req.CategoryID,
		Amount:               req.Amount,
		Note:                 req.Note,
		ExcludeFromReport:    req.ExcludeFromReport,
		Attachments:          StringSlice(req.Attachments),
		DebtDirection:        direction,
		DebtStatus:           status,
		RelatedTransactionID: req.RelatedTransactionID,
	}
	if req.OccurredAt != nil {
		tx.OccurredAt = *req.OccurredAt
	}

	delta := effect(cat.Type, direction, req.Amount)
	err = s.txRunner.Do(ctx, func(repos TxRepos) error {
		if _, err := applyDelta(ctx, repos.Wallets, userID, req.WalletID, delta); err != nil {
			return err
		}
		if err := repos.Transactions.Create(ctx, tx); err != nil {
			return err
		}
		if req.RelatedTransactionID != nil {
			original, err := repos.Transactions.GetByUserAndID(ctx, userID, *req.RelatedTransactionID)
			if err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrRelatedTransactionNotFound
				}
				return err
			}
			original.DebtStatus = DebtStatusCompleted
			if err := repos.Transactions.Update(ctx, original); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	return toResponse(tx, cat.Type), nil
}

func (s *service) GetByID(ctx context.Context, userID, transactionID uuid.UUID) (*TransactionResponse, error) {
	tx, err := s.repo.GetByUserAndID(ctx, userID, transactionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTransactionNotFound
		}
		return nil, err
	}
	cat, err := s.loadCategory(ctx, userID, tx.CategoryID)
	if err != nil {
		return nil, err
	}
	return toResponse(tx, cat.Type), nil
}

func (s *service) GetAllByUserID(ctx context.Context, userID uuid.UUID, filter TransactionFilter, page, pageSize int) ([]*TransactionResponse, *pkg.PaginationMeta, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	offset := (page - 1) * pageSize
	transactions, total, err := s.repo.GetAllByUserID(ctx, userID, filter, offset, pageSize)
	if err != nil {
		return nil, nil, err
	}

	responses := make([]*TransactionResponse, 0, len(transactions))
	for _, tx := range transactions {
		cat, err := s.loadCategory(ctx, userID, tx.CategoryID)
		if err != nil {
			return nil, nil, err
		}
		responses = append(responses, toResponse(tx, cat.Type))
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

func (s *service) Update(ctx context.Context, userID, transactionID uuid.UUID, req UpdateTransactionRequest) (*TransactionResponse, error) {
	tx, err := s.repo.GetByUserAndID(ctx, userID, transactionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTransactionNotFound
		}
		return nil, err
	}
	oldCat, err := s.loadCategory(ctx, userID, tx.CategoryID)
	if err != nil {
		return nil, err
	}
	oldEffect := effect(oldCat.Type, tx.DebtDirection, tx.Amount)

	newWalletID := tx.WalletID
	if req.WalletID != nil {
		newWalletID = *req.WalletID
	}
	newCategoryID := tx.CategoryID
	if req.CategoryID != nil {
		newCategoryID = *req.CategoryID
	}
	newCat, err := s.loadCategory(ctx, userID, newCategoryID)
	if err != nil {
		return nil, err
	}
	if _, err := s.walletRepo.GetByUserAndID(ctx, userID, newWalletID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, wallet.ErrWalletNotFound
		}
		return nil, err
	}

	newAmount := tx.Amount
	if req.Amount != nil {
		if *req.Amount <= 0 {
			return nil, ErrInvalidAmount
		}
		newAmount = *req.Amount
	}

	oldWalletID := tx.WalletID

	// Resolve debt fields. related_transaction_id is immutable after
	// creation; changing category away from DEBT unlinks it.
	newDirection := tx.DebtDirection
	newStatus := tx.DebtStatus
	newRelated := tx.RelatedTransactionID
	unlinkRelatedID := (*uuid.UUID)(nil)
	if newCat.Type != txcategory.CategoryTypeDebt {
		if req.DebtDirection != nil || req.DebtStatus != nil {
			return nil, ErrDebtFieldsNotAllowed
		}
		if newRelated != nil {
			unlinkRelatedID = newRelated
		}
		newDirection = nil
		newRelated = nil
		newStatus = DebtStatusCompleted
	} else {
		if req.DebtDirection != nil {
			if tx.RelatedTransactionID != nil {
				return nil, ErrInvalidDebtChange
			}
			if tx.DebtDirection != nil && *tx.DebtDirection == DebtDirectionLend {
				linked, err := s.repo.CountByRelatedID(ctx, userID, tx.ID)
				if err != nil {
					return nil, err
				}
				if linked > 0 {
					return nil, ErrLoanHasCollections
				}
			}
			d := *req.DebtDirection
			newDirection = &d
		}
		if newDirection == nil {
			return nil, ErrDebtDirectionRequired
		}
		if req.DebtStatus != nil {
			newStatus = *req.DebtStatus
		} else if req.DebtDirection != nil {
			if *newDirection == DebtDirectionLend {
				newStatus = DebtStatusPending
			} else {
				newStatus = DebtStatusCompleted
			}
		}
	}

	if req.Note != nil {
		tx.Note = *req.Note
	}
	if req.OccurredAt != nil {
		tx.OccurredAt = *req.OccurredAt
	}
	if req.ExcludeFromReport != nil {
		tx.ExcludeFromReport = *req.ExcludeFromReport
	}
	if req.ClearAttachments {
		tx.Attachments = StringSlice{}
	} else if req.Attachments != nil {
		if err := validateAttachments(req.Attachments); err != nil {
			return nil, err
		}
		tx.Attachments = StringSlice(req.Attachments)
	}

	tx.WalletID = newWalletID
	tx.CategoryID = newCategoryID
	tx.Amount = newAmount
	tx.DebtDirection = newDirection
	tx.DebtStatus = newStatus
	tx.RelatedTransactionID = newRelated
	newEffect := effect(newCat.Type, newDirection, newAmount)

	err = s.txRunner.Do(ctx, func(repos TxRepos) error {
		if _, err := applyDelta(ctx, repos.Wallets, userID, oldWalletID, -oldEffect); err != nil {
			return err
		}
		if _, err := applyDelta(ctx, repos.Wallets, userID, newWalletID, newEffect); err != nil {
			return err
		}
		if unlinkRelatedID != nil {
			original, err := repos.Transactions.GetByUserAndID(ctx, userID, *unlinkRelatedID)
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil {
				original.DebtStatus = DebtStatusPending
				if err := repos.Transactions.Update(ctx, original); err != nil {
					return err
				}
			}
		}
		if err := repos.Transactions.Update(ctx, tx); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTransactionNotFound
			}
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return toResponse(tx, newCat.Type), nil
}

func (s *service) Delete(ctx context.Context, userID, transactionID uuid.UUID) error {
	tx, err := s.repo.GetByUserAndID(ctx, userID, transactionID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTransactionNotFound
		}
		return err
	}
	cat, err := s.loadCategory(ctx, userID, tx.CategoryID)
	if err != nil {
		return err
	}

	if tx.DebtDirection != nil && *tx.DebtDirection == DebtDirectionLend {
		linked, err := s.repo.CountByRelatedID(ctx, userID, tx.ID)
		if err != nil {
			return err
		}
		if linked > 0 {
			return ErrLoanHasCollections
		}
	}

	reverse := -effect(cat.Type, tx.DebtDirection, tx.Amount)
	relatedID := tx.RelatedTransactionID

	return s.txRunner.Do(ctx, func(repos TxRepos) error {
		if _, err := applyDelta(ctx, repos.Wallets, userID, tx.WalletID, reverse); err != nil {
			return err
		}
		if relatedID != nil {
			original, err := repos.Transactions.GetByUserAndID(ctx, userID, *relatedID)
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			if err == nil {
				original.DebtStatus = DebtStatusPending
				if err := repos.Transactions.Update(ctx, original); err != nil {
					return err
				}
			}
		}
		if err := repos.Transactions.DeleteByUserID(ctx, userID, transactionID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrTransactionNotFound
			}
			return err
		}
		return nil
	})
}

func (s *service) GetSummary(ctx context.Context, userID uuid.UUID, walletID *uuid.UUID, from, to *time.Time) (*SummaryResponse, error) {
	items, err := s.repo.SummaryByUserID(ctx, userID, walletID, from, to)
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []SummaryItem{}
	}
	net := map[string]int64{}
	for _, item := range items {
		switch item.Type {
		case "INCOME", "COLLECT":
			net[item.Currency] += item.Total
		default:
			net[item.Currency] -= item.Total
		}
	}
	return &SummaryResponse{Items: items, NetByCurrency: net}, nil
}
