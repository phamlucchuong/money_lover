package wallet_test

import (
	"context"
	"testing"

	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeRepo struct {
	wallets        map[uuid.UUID]*wallet.Wallet
	getByNameErr   error
	getByNameFound *wallet.Wallet
	createErr      error
	updateErr      error
	deleteErr      error
	clearDefaultFn func(userID, exceptID uuid.UUID) error
	clearedDefault bool
	totals         map[string]int64
	count          int64
	def            *wallet.Wallet
	defErr         error
	withTxErr      error
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{wallets: map[uuid.UUID]*wallet.Wallet{}}
}

func (f *fakeRepo) WithTx(_ context.Context, fn func(wallet.Repository) error) error {
	if f.withTxErr != nil {
		return f.withTxErr
	}
	return fn(f)
}

func (f *fakeRepo) Create(_ context.Context, w *wallet.Wallet) error {
	if f.createErr != nil {
		return f.createErr
	}
	if w.ID == uuid.Nil {
		w.ID = uuid.New()
	}
	cp := *w
	f.wallets[w.ID] = &cp
	return nil
}

func (f *fakeRepo) GetByUserAndID(_ context.Context, userID, walletID uuid.UUID) (*wallet.Wallet, error) {
	w, ok := f.wallets[walletID]
	if !ok || w.UserID != userID {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *w
	return &cp, nil
}

func (f *fakeRepo) GetByUserAndName(_ context.Context, userID uuid.UUID, name string) (*wallet.Wallet, error) {
	if f.getByNameFound != nil {
		cp := *f.getByNameFound
		return &cp, nil
	}
	if f.getByNameErr != nil {
		return nil, f.getByNameErr
	}
	for _, w := range f.wallets {
		if w.UserID == userID && w.Name == name {
			cp := *w
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeRepo) GetAllByUserID(_ context.Context, userID uuid.UUID, offset, limit int) ([]*wallet.Wallet, int64, error) {
	var all []*wallet.Wallet
	for _, w := range f.wallets {
		if w.UserID == userID {
			cp := *w
			all = append(all, &cp)
		}
	}
	total := int64(len(all))
	if offset > len(all) {
		return []*wallet.Wallet{}, total, nil
	}
	end := offset + limit
	if end > len(all) {
		end = len(all)
	}
	return all[offset:end], total, nil
}

func (f *fakeRepo) Update(_ context.Context, w *wallet.Wallet) error {
	if f.updateErr != nil {
		return f.updateErr
	}
	existing, ok := f.wallets[w.ID]
	if !ok || existing.UserID != w.UserID {
		return gorm.ErrRecordNotFound
	}
	cp := *w
	f.wallets[w.ID] = &cp
	return nil
}

func (f *fakeRepo) DeleteByUserID(_ context.Context, userID, walletID uuid.UUID) error {
	if f.deleteErr != nil {
		return f.deleteErr
	}
	w, ok := f.wallets[walletID]
	if !ok || w.UserID != userID {
		return gorm.ErrRecordNotFound
	}
	delete(f.wallets, walletID)
	return nil
}

func (f *fakeRepo) ClearDefault(_ context.Context, userID, exceptID uuid.UUID) error {
	if f.clearDefaultFn != nil {
		return f.clearDefaultFn(userID, exceptID)
	}
	f.clearedDefault = true
	for _, w := range f.wallets {
		if w.UserID == userID && w.ID != exceptID {
			w.IsDefault = false
		}
	}
	return nil
}

func (f *fakeRepo) GetDefaultByUserID(_ context.Context, userID uuid.UUID) (*wallet.Wallet, error) {
	if f.defErr != nil {
		return nil, f.defErr
	}
	if f.def != nil {
		cp := *f.def
		return &cp, nil
	}
	for _, w := range f.wallets {
		if w.UserID == userID && w.IsDefault {
			cp := *w
			return &cp, nil
		}
	}
	return nil, gorm.ErrRecordNotFound
}

func (f *fakeRepo) CountByUserID(_ context.Context, userID uuid.UUID) (int64, error) {
	if f.count != 0 {
		return f.count, nil
	}
	var n int64
	for _, w := range f.wallets {
		if w.UserID == userID {
			n++
		}
	}
	return n, nil
}

func (f *fakeRepo) TotalsByCurrency(_ context.Context, _ uuid.UUID) (map[string]int64, error) {
	if f.totals != nil {
		return f.totals, nil
	}
	return map[string]int64{}, nil
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }
func i64Ptr(n int64) *int64   { return &n }

func TestService_Create_Success(t *testing.T) {
	repo := newFakeRepo()
	repo.getByNameErr = gorm.ErrRecordNotFound
	svc := wallet.NewService(repo, nil, nil)

	userID := uuid.New()
	resp, err := svc.Create(context.Background(), userID, wallet.CreateWalletRequest{
		Name:       "Cash",
		WalletType: wallet.WalletTypeCash,
		Currency:   wallet.CurrencyVND,
		Amount:     1000,
		Icon:       "💵",
	})
	require.NoError(t, err)
	require.NotNil(t, resp)
	assert.Equal(t, "Cash", resp.Name)
	assert.Equal(t, int64(1000), resp.Amount)
	assert.Equal(t, "💵", resp.Icon)
	assert.Equal(t, userID, resp.UserID)
}

func TestService_Create_Duplicate(t *testing.T) {
	repo := newFakeRepo()
	existingID := uuid.New()
	userID := uuid.New()
	repo.wallets[existingID] = &wallet.Wallet{ID: existingID, Name: "Cash", UserID: userID}
	svc := wallet.NewService(repo, nil, nil)

	_, err := svc.Create(context.Background(), userID, wallet.CreateWalletRequest{
		Name:       "Cash",
		WalletType: wallet.WalletTypeCash,
		Currency:   wallet.CurrencyVND,
	})
	require.ErrorIs(t, err, wallet.ErrWalletAlreadyExists)
}

func TestService_Create_NegativeAmount(t *testing.T) {
	svc := wallet.NewService(newFakeRepo(), nil, nil)
	_, err := svc.Create(context.Background(), uuid.New(), wallet.CreateWalletRequest{
		Name:       "Cash",
		WalletType: wallet.WalletTypeCash,
		Currency:   wallet.CurrencyVND,
		Amount:     -1,
	})
	require.ErrorIs(t, err, wallet.ErrInvalidAmount)
}

func TestService_Create_DefaultClearsOthers(t *testing.T) {
	repo := newFakeRepo()
	repo.getByNameErr = gorm.ErrRecordNotFound
	svc := wallet.NewService(repo, nil, nil)

	userID := uuid.New()
	oldID := uuid.New()
	repo.wallets[oldID] = &wallet.Wallet{ID: oldID, Name: "Old", UserID: userID, IsDefault: true}

	_, err := svc.Create(context.Background(), userID, wallet.CreateWalletRequest{
		Name:       "New",
		WalletType: wallet.WalletTypeBank,
		Currency:   wallet.CurrencyVND,
		IsDefault:  true,
	})
	require.NoError(t, err)
	assert.True(t, repo.clearedDefault)
	assert.False(t, repo.wallets[oldID].IsDefault)
}

func TestService_Update_FrozenBlocked(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	wid := uuid.New()
	repo.wallets[wid] = &wallet.Wallet{ID: wid, Name: "Cash", UserID: userID, IsFrozen: true}
	svc := wallet.NewService(repo, nil, nil)

	_, err := svc.Update(context.Background(), userID, wid, wallet.UpdateWalletRequest{Name: strPtr("New")})
	require.ErrorIs(t, err, wallet.ErrWalletFrozen)
}

func TestService_Update_PartialKeepsZeroValues(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	wid := uuid.New()
	repo.wallets[wid] = &wallet.Wallet{
		ID: wid, Name: "Cash", UserID: userID,
		WalletType: wallet.WalletTypeCash, Currency: wallet.CurrencyVND,
		Amount: 5000, Notification: true, IsSummary: true,
	}
	repo.getByNameErr = gorm.ErrRecordNotFound
	svc := wallet.NewService(repo, nil, nil)

	resp, err := svc.Update(context.Background(), userID, wid, wallet.UpdateWalletRequest{
		Amount: i64Ptr(0),
		Icon:   strPtr("🏦"),
	})
	require.NoError(t, err)
	assert.Equal(t, int64(0), resp.Amount)
	assert.Equal(t, "🏦", resp.Icon)
	assert.True(t, resp.Notification)
}

func TestService_Update_DuplicateName(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	wid := uuid.New()
	otherID := uuid.New()
	repo.wallets[wid] = &wallet.Wallet{ID: wid, Name: "A", UserID: userID}
	repo.wallets[otherID] = &wallet.Wallet{ID: otherID, Name: "B", UserID: userID}
	svc := wallet.NewService(repo, nil, nil)

	_, err := svc.Update(context.Background(), userID, wid, wallet.UpdateWalletRequest{Name: strPtr("B")})
	require.ErrorIs(t, err, wallet.ErrWalletAlreadyExists)
}

func TestService_Delete_FrozenBlocked(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	wid := uuid.New()
	repo.wallets[wid] = &wallet.Wallet{ID: wid, Name: "Cash", UserID: userID, IsFrozen: true}
	svc := wallet.NewService(repo, nil, nil)

	err := svc.Delete(context.Background(), userID, wid)
	require.ErrorIs(t, err, wallet.ErrWalletFrozen)
}

func TestService_Transfer_Success(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	fromID, toID := uuid.New(), uuid.New()
	repo.wallets[fromID] = &wallet.Wallet{ID: fromID, Name: "A", UserID: userID, Currency: wallet.CurrencyVND, Amount: 1000}
	repo.wallets[toID] = &wallet.Wallet{ID: toID, Name: "B", UserID: userID, Currency: wallet.CurrencyVND, Amount: 200}
	svc := wallet.NewService(repo, nil, nil)

	resp, err := svc.Transfer(context.Background(), userID, wallet.TransferWalletRequest{
		FromWalletID: fromID, ToWalletID: toID, Amount: 300,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(700), resp.FromWallet.Amount)
	assert.Equal(t, int64(500), resp.ToWallet.Amount)
}

func TestService_Transfer_Insufficient(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	fromID, toID := uuid.New(), uuid.New()
	repo.wallets[fromID] = &wallet.Wallet{ID: fromID, Name: "A", UserID: userID, Currency: wallet.CurrencyVND, Amount: 100}
	repo.wallets[toID] = &wallet.Wallet{ID: toID, Name: "B", UserID: userID, Currency: wallet.CurrencyVND, Amount: 0}
	svc := wallet.NewService(repo, nil, nil)

	_, err := svc.Transfer(context.Background(), userID, wallet.TransferWalletRequest{
		FromWalletID: fromID, ToWalletID: toID, Amount: 500,
	})
	require.ErrorIs(t, err, wallet.ErrInsufficientBalance)
}

func TestService_Transfer_SameWallet(t *testing.T) {
	svc := wallet.NewService(newFakeRepo(), nil, nil)
	id := uuid.New()
	_, err := svc.Transfer(context.Background(), uuid.New(), wallet.TransferWalletRequest{
		FromWalletID: id, ToWalletID: id, Amount: 10,
	})
	require.ErrorIs(t, err, wallet.ErrSameWallet)
}

func TestService_Transfer_CurrencyMismatch(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	fromID, toID := uuid.New(), uuid.New()
	repo.wallets[fromID] = &wallet.Wallet{ID: fromID, Name: "A", UserID: userID, Currency: wallet.CurrencyVND, Amount: 1000}
	repo.wallets[toID] = &wallet.Wallet{ID: toID, Name: "B", UserID: userID, Currency: wallet.CurrencyUSD, Amount: 0}
	svc := wallet.NewService(repo, nil, nil)

	_, err := svc.Transfer(context.Background(), userID, wallet.TransferWalletRequest{
		FromWalletID: fromID, ToWalletID: toID, Amount: 10,
	})
	require.ErrorIs(t, err, wallet.ErrCurrencyMismatch)
}

func TestService_Transfer_FrozenBlocked(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	fromID, toID := uuid.New(), uuid.New()
	repo.wallets[fromID] = &wallet.Wallet{ID: fromID, Name: "A", UserID: userID, Currency: wallet.CurrencyVND, Amount: 1000, IsFrozen: true}
	repo.wallets[toID] = &wallet.Wallet{ID: toID, Name: "B", UserID: userID, Currency: wallet.CurrencyVND, Amount: 0}
	svc := wallet.NewService(repo, nil, nil)

	_, err := svc.Transfer(context.Background(), userID, wallet.TransferWalletRequest{
		FromWalletID: fromID, ToWalletID: toID, Amount: 10,
	})
	require.ErrorIs(t, err, wallet.ErrWalletFrozen)
}

func TestService_Freeze_Unfreeze(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	wid := uuid.New()
	repo.wallets[wid] = &wallet.Wallet{ID: wid, Name: "Cash", UserID: userID}
	svc := wallet.NewService(repo, nil, nil)

	frozen, err := svc.Freeze(context.Background(), userID, wid)
	require.NoError(t, err)
	assert.True(t, frozen.IsFrozen)

	again, err := svc.Freeze(context.Background(), userID, wid)
	require.NoError(t, err)
	assert.True(t, again.IsFrozen)

	open, err := svc.Unfreeze(context.Background(), userID, wid)
	require.NoError(t, err)
	assert.False(t, open.IsFrozen)
}

func TestService_GetSummary(t *testing.T) {
	repo := newFakeRepo()
	userID := uuid.New()
	repo.count = 2
	repo.totals = map[string]int64{"VND": 1500}
	defID := uuid.New()
	repo.def = &wallet.Wallet{ID: defID, Name: "Main", UserID: userID, IsDefault: true, Currency: wallet.CurrencyVND, Amount: 1500}
	svc := wallet.NewService(repo, nil, nil)

	resp, err := svc.GetSummary(context.Background(), userID)
	require.NoError(t, err)
	assert.Equal(t, int64(2), resp.TotalWallets)
	assert.Equal(t, int64(1500), resp.TotalsByCurrency["VND"])
	require.NotNil(t, resp.DefaultWallet)
	assert.Equal(t, defID, resp.DefaultWallet.ID)
}
