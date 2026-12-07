package telegram_test

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"

	"chuongpl/quan-ly-chi-tieu/internal/features/telegram"
	"chuongpl/quan-ly-chi-tieu/internal/features/transaction"
	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"
	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"
	"chuongpl/quan-ly-chi-tieu/internal/pkg"
	"chuongpl/quan-ly-chi-tieu/internal/platform/cache"

	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type fakeClient struct {
	mu   sync.Mutex
	sent map[int64][]string
}

func (f *fakeClient) GetMe(_ context.Context) (int64, string, error) {
	return 1, "moneybot", nil
}

func (f *fakeClient) SetWebhook(_ context.Context, _, _ string) error { return nil }

func (f *fakeClient) DeleteWebhook(_ context.Context) error { return nil }

func (f *fakeClient) GetWebhookInfo(_ context.Context) (*telegram.WebhookInfo, error) {
	return &telegram.WebhookInfo{}, nil
}

func (f *fakeClient) SendMessage(_ context.Context, chatID int64, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sent == nil {
		f.sent = map[int64][]string{}
	}
	f.sent[chatID] = append(f.sent[chatID], text)
	return nil
}

func (f *fakeClient) last(chatID int64) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	msgs := f.sent[chatID]
	if len(msgs) == 0 {
		return ""
	}
	return msgs[len(msgs)-1]
}

type fakeAccountRepo struct {
	telegram.Repository
	byUser     map[uuid.UUID]*telegram.TelegramAccount
	byTelegram map[int64]*telegram.TelegramAccount
}

func (f *fakeAccountRepo) Create(_ context.Context, a *telegram.TelegramAccount) error {
	if a.ID == uuid.Nil {
		a.ID = uuid.New()
	}
	cp := *a
	f.byUser[a.UserID] = &cp
	f.byTelegram[a.TelegramID] = &cp
	return nil
}

func (f *fakeAccountRepo) GetByUserID(_ context.Context, userID uuid.UUID) (*telegram.TelegramAccount, error) {
	a, ok := f.byUser[userID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *a
	return &cp, nil
}

func (f *fakeAccountRepo) GetByTelegramID(_ context.Context, telegramID int64) (*telegram.TelegramAccount, error) {
	a, ok := f.byTelegram[telegramID]
	if !ok {
		return nil, gorm.ErrRecordNotFound
	}
	cp := *a
	return &cp, nil
}

func (f *fakeAccountRepo) Update(_ context.Context, a *telegram.TelegramAccount) error {
	existing, ok := f.byTelegram[a.TelegramID]
	if !ok {
		for _, acc := range f.byUser {
			if acc.ID == a.ID {
				existing = acc
				break
			}
		}
	}
	if existing == nil {
		return gorm.ErrRecordNotFound
	}
	oldTg := existing.TelegramID
	cp := *a
	delete(f.byTelegram, oldTg)
	f.byUser[a.UserID] = &cp
	f.byTelegram[a.TelegramID] = &cp
	return nil
}

func (f *fakeAccountRepo) DeleteByUserID(_ context.Context, userID uuid.UUID) error {
	a, ok := f.byUser[userID]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	delete(f.byUser, userID)
	delete(f.byTelegram, a.TelegramID)
	return nil
}

func (f *fakeAccountRepo) DeleteByTelegramID(_ context.Context, telegramID int64) error {
	a, ok := f.byTelegram[telegramID]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	delete(f.byTelegram, telegramID)
	delete(f.byUser, a.UserID)
	return nil
}

type fakeWallets struct {
	wallet.Service
	list []*wallet.WalletResponse
	byID map[uuid.UUID]*wallet.WalletResponse
}

func (f *fakeWallets) GetAllByUserID(_ context.Context, _ uuid.UUID, _, _ int) ([]*wallet.WalletResponse, *pkg.PaginationMeta, error) {
	return f.list, &pkg.PaginationMeta{Page: 1, PageSize: 20, TotalItems: len(f.list), TotalPages: 1}, nil
}

func (f *fakeWallets) GetByID(_ context.Context, _ uuid.UUID, id uuid.UUID) (*wallet.WalletResponse, error) {
	if w, ok := f.byID[id]; ok {
		return w, nil
	}
	return nil, wallet.ErrWalletNotFound
}

type fakeTxs struct {
	transaction.Service
	created []transaction.CreateTransactionRequest
	list    []*transaction.TransactionResponse
}

func (f *fakeTxs) Create(_ context.Context, _ uuid.UUID, req transaction.CreateTransactionRequest) (*transaction.TransactionResponse, error) {
	f.created = append(f.created, req)
	return &transaction.TransactionResponse{
		ID: req.WalletID, Amount: req.Amount, SignedAmount: -req.Amount,
		WalletID: req.WalletID, CategoryID: req.CategoryID,
	}, nil
}

func (f *fakeTxs) GetAllByUserID(_ context.Context, _ uuid.UUID, _ transaction.TransactionFilter, _, _ int) ([]*transaction.TransactionResponse, *pkg.PaginationMeta, error) {
	return f.list, &pkg.PaginationMeta{Page: 1, PageSize: 20, TotalItems: len(f.list), TotalPages: 1}, nil
}

type fakeCats struct {
	txcategory.Service
	list []*txcategory.CategoryResponse
}

func (f *fakeCats) GetAllByUserID(_ context.Context, _ uuid.UUID, _ txcategory.CategoryFilter, _, _ int) ([]*txcategory.CategoryResponse, *pkg.PaginationMeta, error) {
	return f.list, &pkg.PaginationMeta{Page: 1, PageSize: 20, TotalItems: len(f.list), TotalPages: 1}, nil
}

type harness struct {
	svc     telegram.Service
	bot     *fakeClient
	repo    *fakeAccountRepo
	wallets *fakeWallets
	txs     *fakeTxs
	cats    *fakeCats
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	mr, err := miniredis.Run()
	require.NoError(t, err)
	t.Cleanup(mr.Close)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	repo := &fakeAccountRepo{byUser: map[uuid.UUID]*telegram.TelegramAccount{}, byTelegram: map[int64]*telegram.TelegramAccount{}}
	h := &harness{
		bot:     &fakeClient{},
		repo:    repo,
		wallets: &fakeWallets{byID: map[uuid.UUID]*wallet.WalletResponse{}},
		txs:     &fakeTxs{},
		cats:    &fakeCats{},
	}
	h.svc = telegram.NewService(repo, cache.NewRedisCache(rdb), h.wallets, h.txs, h.cats, slog.New(slog.NewJSONHandler(io.Discard, nil)))
	return h
}

func upd(chatID, fromID int64, text string) telegram.Update {
	return telegram.Update{UpdateID: 1, Message: &telegram.Message{
		MessageID: 1, From: &telegram.User{ID: fromID, Username: "alice"},
		Chat: telegram.Chat{ID: chatID}, Text: text,
	}}
}

func TestLinkFlow_StartWithCode(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	userID := uuid.New()

	code, err := h.svc.CreateLinkCode(ctx, userID)
	require.NoError(t, err)
	require.Len(t, code, 6)

	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "/start "+code)))
	require.Contains(t, h.bot.last(100), "Liên kết thành công")

	account, err := h.repo.GetByTelegramID(ctx, 555)
	require.NoError(t, err)
	require.Equal(t, userID, account.UserID)
}

func TestLinkFlow_BadCode(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "/link 000000")))
	require.Contains(t, h.bot.last(100), "Mã không đúng")
}

func TestUnlinkedGuard(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()

	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "/wallets")))
	require.Contains(t, h.bot.last(100), "chưa liên kết")
}

func TestAddFlow_HappyPath(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	userID := uuid.New()
	walletID := uuid.New()
	catID := uuid.New()
	h.repo.byTelegram[555] = &telegram.TelegramAccount{UserID: userID, TelegramID: 555}
	h.wallets.list = []*wallet.WalletResponse{
		{ID: walletID, Name: "Cash", Currency: "VND", Amount: 1000000, IsDefault: true},
	}
	h.wallets.byID[walletID] = h.wallets.list[0]
	h.cats.list = []*txcategory.CategoryResponse{
		{ID: catID, Name: "Ăn uống", Type: txcategory.CategoryTypeExpense},
	}

	steps := []string{"/add", "50k", "1", "1", "1", "phở bò", "yes"}
	for _, text := range steps {
		require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, text)))
	}
	require.Len(t, h.txs.created, 1)
	created := h.txs.created[0]
	require.Equal(t, walletID, created.WalletID)
	require.Equal(t, catID, created.CategoryID)
	require.Equal(t, int64(50000), created.Amount)
	require.Equal(t, "phở bò", created.Note)
	require.Contains(t, h.bot.last(100), "Đã lưu")
}

func TestAddFlow_Cancel(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	userID := uuid.New()
	h.repo.byTelegram[555] = &telegram.TelegramAccount{UserID: userID, TelegramID: 555}

	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "/add")))
	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "/cancel")))
	require.Contains(t, h.bot.last(100), "hủy")
	require.Empty(t, h.txs.created)
}

func TestHistory_Empty(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	h.repo.byTelegram[555] = &telegram.TelegramAccount{UserID: uuid.New(), TelegramID: 555}

	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "/history")))
	require.Contains(t, h.bot.last(100), "Chưa có giao dịch")
}

func TestGetAccount_LinkedAndUnlinked(t *testing.T) {
	h := newHarness(t)
	ctx := context.Background()
	userID := uuid.New()

	_, err := h.svc.GetAccount(ctx, userID)
	require.ErrorIs(t, err, telegram.ErrTelegramNotLinked)

	h.repo.byUser[userID] = &telegram.TelegramAccount{UserID: userID, TelegramID: 555, Username: "alice"}
	account, err := h.svc.GetAccount(ctx, userID)
	require.NoError(t, err)
	require.Equal(t, int64(555), account.TelegramID)

	require.NoError(t, h.svc.UnlinkByUser(ctx, userID))
	_, err = h.svc.GetAccount(ctx, userID)
	require.ErrorIs(t, err, telegram.ErrTelegramNotLinked)
}

func TestParseAmount(t *testing.T) {
	// Exercised indirectly through the /add flow's first step.
	h := newHarness(t)
	ctx := context.Background()
	h.repo.byTelegram[555] = &telegram.TelegramAccount{UserID: uuid.New(), TelegramID: 555}

	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "/add")))
	require.NoError(t, h.svc.HandleUpdate(ctx, h.bot, upd(100, 555, "not-a-number")))
	require.Contains(t, h.bot.last(100), "Số tiền chưa đúng")
}
