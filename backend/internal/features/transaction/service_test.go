package transaction_test

import (
	"context"
	"testing"

	"chuongpl/quan-ly-chi-tieu/internal/features/transaction"
	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"
	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeTxRepo struct {
	transaction.Repository
	txs     map[uuid.UUID]*transaction.Transaction
	deleted map[uuid.UUID]bool
}

func newFakeTxRepo() *fakeTxRepo {
	return &fakeTxRepo{txs: map[uuid.UUID]*transaction.Transaction{}, deleted: map[uuid.UUID]bool{}}
}

func (f *fakeTxRepo) Create(_ context.Context, tx *transaction.Transaction) error {
	if tx.ID == uuid.Nil {
		tx.ID = uuid.New()
	}
	cp := *tx
	f.txs[tx.ID] = &cp
	return nil
}

func (f *fakeTxRepo) GetByUserAndID(_ context.Context, userID, txID uuid.UUID) (*transaction.Transaction, error) {
	tx, ok := f.txs[txID]
	if !ok || tx.UserID != userID || f.deleted[txID] {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *tx
	return &cp, nil
}

func (f *fakeTxRepo) Update(_ context.Context, tx *transaction.Transaction) error {
	existing, ok := f.txs[tx.ID]
	if !ok || existing.UserID != tx.UserID || f.deleted[tx.ID] {
		return gorm.ErrRecordNotFound
	}
	cp := *tx
	f.txs[tx.ID] = &cp
	return nil
}

func (f *fakeTxRepo) DeleteByUserID(_ context.Context, userID, txID uuid.UUID) error {
	tx, ok := f.txs[txID]
	if !ok || tx.UserID != userID || f.deleted[txID] {
		return gorm.ErrRecordNotFound
	}
	f.deleted[txID] = true
	return nil
}

func (f *fakeTxRepo) CountByRelatedID(_ context.Context, userID, relatedID uuid.UUID) (int64, error) {
	var n int64
	for id, tx := range f.txs {
		if f.deleted[id] {
			continue
		}
		if tx.UserID == userID && tx.RelatedTransactionID != nil && *tx.RelatedTransactionID == relatedID {
			n++
		}
	}
	return n, nil
}

type fakeWalletRepo struct {
	wallet.Repository
	wallets map[uuid.UUID]*wallet.Wallet
}

func (f *fakeWalletRepo) GetByUserAndID(_ context.Context, userID, walletID uuid.UUID) (*wallet.Wallet, error) {
	w, ok := f.wallets[walletID]
	if !ok || w.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *w
	return &cp, nil
}

func (f *fakeWalletRepo) Update(_ context.Context, w *wallet.Wallet) error {
	existing, ok := f.wallets[w.ID]
	if !ok || existing.UserID != w.UserID {
		return gorm.ErrRecordNotFound
	}
	cp := *w
	f.wallets[w.ID] = &cp
	return nil
}

type fakeCategoryRepo struct {
	txcategory.Repository
	categories map[uuid.UUID]*txcategory.Category
}

func (f *fakeCategoryRepo) GetByUserAndID(_ context.Context, userID, categoryID uuid.UUID) (*txcategory.Category, error) {
	c, ok := f.categories[categoryID]
	if !ok || c.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *c
	return &cp, nil
}

type fakeRunner struct {
	txs  *fakeTxRepo
	ws   *fakeWalletRepo
	cats *fakeCategoryRepo
}

func (f *fakeRunner) Do(_ context.Context, fn func(transaction.TxRepos) error) error {
	return fn(transaction.TxRepos{Transactions: f.txs, Wallets: f.ws, Categories: f.cats})
}

type fixture struct {
	svc      transaction.Service
	txs      *fakeTxRepo
	ws       *fakeWalletRepo
	cats     *fakeCategoryRepo
	userID   uuid.UUID
	walletID uuid.UUID
	expCat   uuid.UUID
	incCat   uuid.UUID
	debtCat  uuid.UUID
}

func newFixture(walletType wallet.WalletType, balance int64) *fixture {
	txs := newFakeTxRepo()
	ws := &fakeWalletRepo{wallets: map[uuid.UUID]*wallet.Wallet{}}
	cats := &fakeCategoryRepo{categories: map[uuid.UUID]*txcategory.Category{}}
	runner := &fakeRunner{txs: txs, ws: ws, cats: cats}
	svc := transaction.NewService(txs, ws, cats, runner, nil, nil)

	userID := uuid.New()
	walletID := uuid.New()
	ws.wallets[walletID] = &wallet.Wallet{ID: walletID, UserID: userID, Name: "Cash", WalletType: walletType, Currency: wallet.CurrencyVND, Amount: balance}

	expID, incID, debtID := uuid.New(), uuid.New(), uuid.New()
	cats.categories[expID] = &txcategory.Category{ID: expID, UserID: userID, Name: "Food", Type: txcategory.CategoryTypeExpense}
	cats.categories[incID] = &txcategory.Category{ID: incID, UserID: userID, Name: "Salary", Type: txcategory.CategoryTypeIncome}
	cats.categories[debtID] = &txcategory.Category{ID: debtID, UserID: userID, Name: "Loans", Type: txcategory.CategoryTypeDebt}

	return &fixture{svc: svc, txs: txs, ws: ws, cats: cats, userID: userID, walletID: walletID, expCat: expID, incCat: incID, debtCat: debtID}
}

func lendDir() *transaction.DebtDirection {
	d := transaction.DebtDirectionLend
	return &d
}

func collectDir() *transaction.DebtDirection {
	d := transaction.DebtDirectionCollect
	return &d
}

func TestService_CreateExpense_DecreasesBalance(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)

	resp, err := f.svc.Create(context.Background(), f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.expCat, Amount: 300, Note: "noodles",
		Attachments: []string{"https://cdn.example.com/a.png"},
	})
	require.NoError(t, err)
	assert.Equal(t, int64(-300), resp.SignedAmount)
	assert.Equal(t, int64(700), f.ws.wallets[f.walletID].Amount)
}

func TestService_CreateIncome_IncreasesBalance(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)

	resp, err := f.svc.Create(context.Background(), f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.incCat, Amount: 500,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(500), resp.SignedAmount)
	assert.Equal(t, int64(1500), f.ws.wallets[f.walletID].Amount)
}

func TestService_Create_OverdraftBlockedForCash(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 100)

	_, err := f.svc.Create(context.Background(), f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.expCat, Amount: 500,
	})
	require.ErrorIs(t, err, wallet.ErrInsufficientBalance)
}

func TestService_Create_OverdraftAllowedForCredit(t *testing.T) {
	f := newFixture(wallet.WalletTypeCreditCard, 100)

	_, err := f.svc.Create(context.Background(), f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.expCat, Amount: 500,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(-400), f.ws.wallets[f.walletID].Amount)
}

func TestService_Create_FrozenWallet(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)
	w := f.ws.wallets[f.walletID]
	w.IsFrozen = true
	f.ws.wallets[f.walletID] = w

	_, err := f.svc.Create(context.Background(), f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.expCat, Amount: 100,
	})
	require.ErrorIs(t, err, wallet.ErrWalletFrozen)
}

func TestService_Create_DebtRequiresDirection(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)

	_, err := f.svc.Create(context.Background(), f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 100,
	})
	require.ErrorIs(t, err, transaction.ErrDebtDirectionRequired)
}

func TestService_Create_NonDebtRejectsDebtFields(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)

	_, err := f.svc.Create(context.Background(), f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.expCat, Amount: 100, DebtDirection: lendDir(),
	})
	require.ErrorIs(t, err, transaction.ErrDebtFieldsNotAllowed)
}

func TestService_Lend_Collect_Lifecycle(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)
	ctx := context.Background()

	lend, err := f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 400, DebtDirection: lendDir(),
	})
	require.NoError(t, err)
	assert.Equal(t, transaction.DebtStatusPending, lend.DebtStatus)
	assert.Equal(t, int64(600), f.ws.wallets[f.walletID].Amount)

	collect, err := f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 400,
		DebtDirection: collectDir(), RelatedTransactionID: &lend.ID,
	})
	require.NoError(t, err)
	assert.Equal(t, transaction.DebtStatusCompleted, collect.DebtStatus)
	assert.Equal(t, int64(1000), f.ws.wallets[f.walletID].Amount)

	updated, err := f.svc.GetByID(ctx, f.userID, lend.ID)
	require.NoError(t, err)
	assert.Equal(t, transaction.DebtStatusCompleted, updated.DebtStatus)

	// Second collection against the settled loan is rejected.
	_, err = f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 100,
		DebtDirection: collectDir(), RelatedTransactionID: &lend.ID,
	})
	require.ErrorIs(t, err, transaction.ErrLoanAlreadySettled)
}

func TestService_Update_RebalancesWallets(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)
	ctx := context.Background()

	created, err := f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.expCat, Amount: 300,
	})
	require.NoError(t, err)
	require.Equal(t, int64(700), f.ws.wallets[f.walletID].Amount)

	otherWallet := uuid.New()
	f.ws.wallets[otherWallet] = &wallet.Wallet{ID: otherWallet, UserID: f.userID, WalletType: wallet.WalletTypeCash, Currency: wallet.CurrencyVND, Amount: 1000}

	amount := int64(200)
	updated, err := f.svc.Update(ctx, f.userID, created.ID, transaction.UpdateTransactionRequest{
		WalletID: &otherWallet, Amount: &amount,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(200), updated.Amount)
	assert.Equal(t, int64(1000), f.ws.wallets[f.walletID].Amount)
	assert.Equal(t, int64(800), f.ws.wallets[otherWallet].Amount)
}

func TestService_Delete_ReversesBalance(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)
	ctx := context.Background()

	created, err := f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.incCat, Amount: 500,
	})
	require.NoError(t, err)
	require.Equal(t, int64(1500), f.ws.wallets[f.walletID].Amount)

	require.NoError(t, f.svc.Delete(ctx, f.userID, created.ID))
	assert.Equal(t, int64(1000), f.ws.wallets[f.walletID].Amount)
}

func TestService_Delete_LendWithCollectionsBlocked(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)
	ctx := context.Background()

	lend, err := f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 400, DebtDirection: lendDir(),
	})
	require.NoError(t, err)
	_, err = f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 400,
		DebtDirection: collectDir(), RelatedTransactionID: &lend.ID,
	})
	require.NoError(t, err)

	require.ErrorIs(t, f.svc.Delete(ctx, f.userID, lend.ID), transaction.ErrLoanHasCollections)
}

func TestService_Delete_CollectReopensLoan(t *testing.T) {
	f := newFixture(wallet.WalletTypeCash, 1000)
	ctx := context.Background()

	lend, err := f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 400, DebtDirection: lendDir(),
	})
	require.NoError(t, err)
	collect, err := f.svc.Create(ctx, f.userID, transaction.CreateTransactionRequest{
		WalletID: f.walletID, CategoryID: f.debtCat, Amount: 400,
		DebtDirection: collectDir(), RelatedTransactionID: &lend.ID,
	})
	require.NoError(t, err)

	require.NoError(t, f.svc.Delete(ctx, f.userID, collect.ID))
	updated, err := f.svc.GetByID(ctx, f.userID, lend.ID)
	require.NoError(t, err)
	assert.Equal(t, transaction.DebtStatusPending, updated.DebtStatus)
	assert.Equal(t, int64(600), f.ws.wallets[f.walletID].Amount)
}
