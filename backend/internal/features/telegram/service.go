package telegram

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"strconv"
	"strings"
	"time"

	"chuongpl/quan-ly-chi-tieu/internal/features/transaction"
	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"
	"chuongpl/quan-ly-chi-tieu/internal/features/wallet"
	"chuongpl/quan-ly-chi-tieu/internal/platform/cache"
	"chuongpl/quan-ly-chi-tieu/internal/platform/db"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var (
	ErrTelegramNotLinked   = errors.New("telegram account is not linked")
	ErrTelegramInvalidCode = errors.New("invalid or expired link code")
	ErrTelegramBusy        = errors.New("finish or cancel the current operation first")
)

const (
	linkCodeTTL = 10 * time.Minute
	convTTL     = 15 * time.Minute

	linkKeyPrefix = "tg:link:"
	convKeyPrefix = "tg:conv:"

	maxHistoryDefault = 5
	maxHistoryLimit   = 20
	maxListOptions    = 100
)

// Conversation steps for the guided /add flow.
const (
	stepAmount   = "amount"
	stepKind     = "kind"
	stepWallet   = "wallet"
	stepCategory = "category"
	stepLoan     = "loan"
	stepNote     = "note"
	stepConfirm  = "confirm"
)

// Kinds offered in the /add flow.
const (
	kindExpense = "EXPENSE"
	kindIncome  = "INCOME"
	kindLend    = "LEND"
	kindCollect = "COLLECT"
)

type listOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type convState struct {
	Step       string       `json:"step"`
	Amount     int64        `json:"amount"`
	Kind       string       `json:"kind"`
	WalletID   string       `json:"wallet_id"`
	CategoryID string       `json:"category_id"`
	RelatedID  string       `json:"related_id"`
	Note       string       `json:"note"`
	Wallets    []listOption `json:"wallets"`
	Categories []listOption `json:"categories"`
	Loans      []listOption `json:"loans"`
}

type Service interface {
	CreateLinkCode(ctx context.Context, userID uuid.UUID) (string, error)
	GetAccount(ctx context.Context, userID uuid.UUID) (*TelegramAccount, error)
	UnlinkByUser(ctx context.Context, userID uuid.UUID) error
	HandleUpdate(ctx context.Context, client BotClient, update Update) error
}

type service struct {
	repo    Repository
	cache   cache.Cache
	wallets wallet.Service
	txs     transaction.Service
	cats    txcategory.Service
	log     *slog.Logger
}

func NewService(repo Repository, cache cache.Cache, wallets wallet.Service, txs transaction.Service, cats txcategory.Service, log *slog.Logger) Service {
	return &service{
		repo:    repo,
		cache:   cache,
		wallets: wallets,
		txs:     txs,
		cats:    cats,
		log:     log,
	}
}

func (s *service) reply(ctx context.Context, client BotClient, chatID int64, text string) error {
	return client.SendMessage(ctx, chatID, text)
}

func linkKey(code string) string { return linkKeyPrefix + code }
func convKey(chatID int64) string {
	return convKeyPrefix + strconv.FormatInt(chatID, 10)
}

func (s *service) CreateLinkCode(ctx context.Context, userID uuid.UUID) (string, error) {
	for i := 0; i < 5; i++ {
		n, err := rand.Int(rand.Reader, big.NewInt(900000))
		if err != nil {
			return "", err
		}
		code := strconv.FormatInt(n.Int64()+100000, 10)
		exists, err := s.cache.Exists(ctx, linkKey(code))
		if err != nil {
			return "", err
		}
		if exists {
			continue
		}
		if err := s.cache.Set(ctx, linkKey(code), userID.String(), linkCodeTTL); err != nil {
			return "", err
		}
		return code, nil
	}
	return "", errors.New("failed to generate link code")
}

func (s *service) GetAccount(ctx context.Context, userID uuid.UUID) (*TelegramAccount, error) {
	account, err := s.repo.GetByUserID(ctx, userID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrTelegramNotLinked
		}
		return nil, err
	}
	return account, nil
}

func (s *service) UnlinkByUser(ctx context.Context, userID uuid.UUID) error {
	if err := s.repo.DeleteByUserID(ctx, userID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrTelegramNotLinked
		}
		return err
	}
	return nil
}

func (s *service) HandleUpdate(ctx context.Context, client BotClient, update Update) error {
	msg := update.Message
	if msg == nil || strings.TrimSpace(msg.Text) == "" {
		return nil
	}
	chatID := msg.Chat.ID
	text := strings.TrimSpace(msg.Text)

	if strings.HasPrefix(text, "/") {
		// Any explicit command abandons the in-progress flow.
		_, existed, _ := s.loadConv(ctx, chatID)
		_ = s.cache.Delete(ctx, convKey(chatID))
		if cmd, _ := splitCommand(text); cmd == "cancel" && existed {
			return s.reply(ctx, client, chatID, "Đã hủy thao tác đang làm.")
		}
		return s.handleCommand(ctx, client, chatID, telegramIDOf(msg), usernameOf(msg), text)
	}

	state, found, err := s.loadConv(ctx, chatID)
	if err != nil {
		return err
	}
	if !found {
		return s.reply(ctx, client, chatID, "Tôi chưa hiểu. Gõ /help để xem các lệnh, hoặc /add để thêm giao dịch.")
	}
	account, err := s.repo.GetByTelegramID(ctx, telegramIDOf(msg))
	if err != nil {
		_ = s.cache.Delete(ctx, convKey(chatID))
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return s.reply(ctx, client, chatID, "Bạn chưa liên kết tài khoản. Lấy mã trong app rồi gửi /link <mã>.")
		}
		return err
	}
	return s.advanceConv(ctx, client, chatID, account.UserID, state, text)
}

func telegramIDOf(msg *Message) int64 {
	if msg.From != nil {
		return msg.From.ID
	}
	return 0
}

func usernameOf(msg *Message) string {
	if msg.From != nil {
		return msg.From.Username
	}
	return ""
}

func splitCommand(text string) (string, []string) {
	fields := strings.Fields(text)
	cmd := strings.TrimPrefix(fields[0], "/")
	if i := strings.Index(cmd, "@"); i >= 0 {
		cmd = cmd[:i]
	}
	return strings.ToLower(cmd), fields[1:]
}

func (s *service) handleCommand(ctx context.Context, client BotClient, chatID, telegramID int64, username, text string) error {
	cmd, args := splitCommand(text)
	switch cmd {
	case "start":
		if len(args) > 0 {
			return s.linkWithCode(ctx, client, chatID, telegramID, username, args[0])
		}
		return s.reply(ctx, client, chatID, "Chào bạn! Tôi là trợ lý quản lý chi tiêu.\nĐể liên kết tài khoản, lấy mã trong app (mục Telegram) rồi gửi:\n/link <mã>\n\nGõ /help để xem mọi lệnh.")
	case "link":
		if len(args) == 0 {
			return s.reply(ctx, client, chatID, "Dùng: /link <mã>. Lấy mã liên kết trong app (mục Telegram, hiệu lực 10 phút).")
		}
		return s.linkWithCode(ctx, client, chatID, telegramID, username, args[0])
	case "unlink":
		if err := s.repo.DeleteByTelegramID(ctx, telegramID); err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return s.reply(ctx, client, chatID, "Tài khoản Telegram này chưa liên kết với ai.")
			}
			return err
		}
		return s.reply(ctx, client, chatID, "Đã hủy liên kết. Gõ /link <mã> để liên kết lại.")
	case "help":
		return s.reply(ctx, client, chatID, helpText)
	case "wallets", "balance", "history", "add", "cancel":
		account, err := s.requireLinked(ctx, client, chatID, telegramID)
		if err != nil {
			if errors.Is(err, ErrTelegramNotLinked) {
				return nil
			}
			return err
		}
		return s.handleAuthedCommand(ctx, client, chatID, account, cmd, args)
	default:
		return s.reply(ctx, client, chatID, "Lệnh chưa hỗ trợ. Gõ /help để xem danh sách lệnh.")
	}
}

func (s *service) requireLinked(ctx context.Context, client BotClient, chatID, telegramID int64) (*TelegramAccount, error) {
	account, err := s.repo.GetByTelegramID(ctx, telegramID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if rerr := s.reply(ctx, client, chatID, "Bạn chưa liên kết tài khoản. Lấy mã trong app rồi gửi /link <mã>."); rerr != nil {
				return nil, rerr
			}
			return nil, ErrTelegramNotLinked
		}
		return nil, err
	}
	return account, nil
}

func (s *service) linkWithCode(ctx context.Context, client BotClient, chatID, telegramID int64, username, code string) error {
	if telegramID == 0 {
		return s.reply(ctx, client, chatID, "Không xác định được tài khoản Telegram của bạn, thử lại sau.")
	}
	code = strings.TrimSpace(code)
	rawUserID, err := s.cache.Get(ctx, linkKey(code))
	if err != nil {
		if errors.Is(err, cache.ErrCacheMiss) {
			return s.reply(ctx, client, chatID, "Mã không đúng hoặc đã hết hạn (10 phút). Lấy mã mới trong app rồi thử lại.")
		}
		return err
	}
	userID, err := uuid.Parse(rawUserID)
	if err != nil {
		return err
	}
	_ = s.cache.Delete(ctx, linkKey(code))

	now := time.Now()
	if existing, err := s.repo.GetByTelegramID(ctx, telegramID); err == nil {
		existing.UserID = userID
		existing.Username = username
		existing.LinkedAt = now
		if err := s.repo.Update(ctx, existing); err != nil {
			return err
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	} else if mine, err := s.repo.GetByUserID(ctx, userID); err == nil {
		mine.TelegramID = telegramID
		mine.Username = username
		mine.LinkedAt = now
		if err := s.repo.Update(ctx, mine); err != nil {
			if db.IsUniqueViolation(err) {
				_ = s.repo.DeleteByTelegramID(ctx, telegramID)
				mine.TelegramID = telegramID
				if err := s.repo.Update(ctx, mine); err != nil {
					return err
				}
			} else {
				return err
			}
		}
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return err
	} else {
		if err := s.repo.Create(ctx, &TelegramAccount{
			UserID:     userID,
			TelegramID: telegramID,
			Username:   username,
			LinkedAt:   now,
		}); err != nil {
			if db.IsUniqueViolation(err) {
				return s.reply(ctx, client, chatID, "Tài khoản này vừa được liên kết ở nơi khác, thử lại.")
			}
			return err
		}
	}

	return s.reply(ctx, client, chatID, "Liên kết thành công! Gõ /wallets để xem ví, /add để thêm giao dịch.")
}

func (s *service) handleAuthedCommand(ctx context.Context, client BotClient, chatID int64, account *TelegramAccount, cmd string, args []string) error {
	switch cmd {
	case "wallets":
		return s.cmdWallets(ctx, client, chatID, account.UserID)
	case "balance":
		return s.cmdBalance(ctx, client, chatID, account.UserID)
	case "history":
		limit := maxHistoryDefault
		if len(args) > 0 {
			n, err := strconv.Atoi(args[0])
			if err != nil || n <= 0 {
				return s.reply(ctx, client, chatID, "Dùng: /history [số lượng, tối đa 20].")
			}
			limit = n
			if limit > maxHistoryLimit {
				limit = maxHistoryLimit
			}
		}
		return s.cmdHistory(ctx, client, chatID, account.UserID, limit)
	case "add":
		return s.startAddFlow(ctx, client, chatID)
	case "cancel":
		return s.reply(ctx, client, chatID, "Không có thao tác nào đang làm.")
	default:
		return s.reply(ctx, client, chatID, "Lệnh chưa hỗ trợ. Gõ /help để xem danh sách lệnh.")
	}
}

func (s *service) cmdWallets(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID) error {
	wallets, _, err := s.wallets.GetAllByUserID(ctx, userID, 1, maxListOptions)
	if err != nil {
		return err
	}
	if len(wallets) == 0 {
		return s.reply(ctx, client, chatID, "Bạn chưa có ví nào. Tạo ví trong app rồi quay lại nhé.")
	}
	var b strings.Builder
	b.WriteString("Danh sách ví:\n")
	for i, w := range wallets {
		fmt.Fprintf(&b, "%d. %s — %s %s", i+1, w.Name, formatMoney(w.Amount), w.Currency)
		if w.IsDefault {
			b.WriteString(" ★")
		}
		if w.IsFrozen {
			b.WriteString(" 🔒")
		}
		b.WriteString("\n")
	}
	return s.reply(ctx, client, chatID, b.String())
}

func (s *service) cmdBalance(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID) error {
	summary, err := s.wallets.GetSummary(ctx, userID)
	if err != nil {
		return err
	}
	if summary.TotalWallets == 0 {
		return s.reply(ctx, client, chatID, "Bạn chưa có ví nào.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Tổng số dư (%d ví tính vào tổng):\n", summary.TotalWallets)
	if len(summary.TotalsByCurrency) == 0 {
		b.WriteString("Chưa có số dư được tính vào tổng.")
		return s.reply(ctx, client, chatID, b.String())
	}
	for currency, total := range summary.TotalsByCurrency {
		fmt.Fprintf(&b, "• %s %s\n", formatMoney(total), currency)
	}
	return s.reply(ctx, client, chatID, b.String())
}

func (s *service) cmdHistory(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, limit int) error {
	txs, _, err := s.txs.GetAllByUserID(ctx, userID, transaction.TransactionFilter{}, 1, limit)
	if err != nil {
		return err
	}
	if len(txs) == 0 {
		return s.reply(ctx, client, chatID, "Chưa có giao dịch nào.")
	}
	walletCache := map[uuid.UUID]string{}
	catCache := map[uuid.UUID]string{}
	var b strings.Builder
	b.WriteString("Giao dịch gần đây:\n")
	for _, tx := range txs {
		currency, ok := walletCache[tx.WalletID]
		if !ok {
			if w, err := s.wallets.GetByID(ctx, userID, tx.WalletID); err == nil {
				currency = string(w.Currency)
			}
			walletCache[tx.WalletID] = currency
		}
		catName, ok := catCache[tx.CategoryID]
		if !ok {
			if c, err := s.cats.GetByID(ctx, userID, tx.CategoryID); err == nil {
				catName = c.Name
			}
			catCache[tx.CategoryID] = catName
		}
		sign := "+"
		if tx.SignedAmount < 0 {
			sign = "-"
		}
		line := fmt.Sprintf("%s%s %s · %s", sign, formatMoney(abs(tx.SignedAmount)), currency, catName)
		if tx.Note != "" {
			line += " · " + tx.Note
		}
		b.WriteString(line + "\n")
	}
	return s.reply(ctx, client, chatID, b.String())
}

func abs(n int64) int64 {
	if n < 0 {
		return -n
	}
	return n
}

func formatMoney(n int64) string {
	neg := n < 0
	if neg {
		n = -n
	}
	digits := strconv.FormatInt(n, 10)
	var out []byte
	for i, c := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, byte(c))
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}

const helpText = `Lệnh hỗ trợ:
/link <mã> — liên kết tài khoản (lấy mã trong app)
/unlink — hủy liên kết
/wallets — xem danh sách ví
/balance — xem tổng số dư
/history [n] — giao dịch gần đây (mặc định 5)
/add — thêm giao dịch theo từng bước
/cancel — hủy thao tác đang làm
/help — xem trợ giúp`
