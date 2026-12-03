package telegram

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"chuongpl/quan-ly-chi-tieu/internal/features/transaction"
	"chuongpl/quan-ly-chi-tieu/internal/features/txcategory"
	"chuongpl/quan-ly-chi-tieu/internal/platform/cache"

	"github.com/google/uuid"
)

func (s *service) saveConv(ctx context.Context, chatID int64, state *convState) error {
	raw, err := json.Marshal(state)
	if err != nil {
		return err
	}
	return s.cache.Set(ctx, convKey(chatID), string(raw), convTTL)
}

func (s *service) loadConv(ctx context.Context, chatID int64) (*convState, bool, error) {
	raw, err := s.cache.Get(ctx, convKey(chatID))
	if err != nil {
		if errors.Is(err, cache.ErrCacheMiss) {
			return nil, false, nil
		}
		return nil, false, err
	}
	var state convState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return nil, false, err
	}
	return &state, true, nil
}

// parseAmount accepts "50000", "50.000", "50,000" and "50k".
func parseAmount(s string) (int64, error) {
	t := strings.ToLower(strings.TrimSpace(s))
	mult := int64(1)
	if strings.HasSuffix(t, "k") {
		mult = 1000
		t = strings.TrimSuffix(t, "k")
	}
	t = strings.ReplaceAll(t, " ", "")
	t = strings.ReplaceAll(t, ".", "")
	t = strings.ReplaceAll(t, ",", "")
	n, err := strconv.ParseInt(t, 10, 64)
	if err != nil || n <= 0 || n > 1_000_000_000_000_000/mult {
		return 0, errors.New("invalid amount")
	}
	return n * mult, nil
}

func kindLabel(kind string) string {
	switch kind {
	case kindIncome:
		return "Thu"
	case kindLend:
		return "Cho vay"
	case kindCollect:
		return "Thu nợ"
	default:
		return "Chi"
	}
}

func categoryTypeOf(kind string) txcategory.CategoryType {
	switch kind {
	case kindIncome:
		return txcategory.CategoryTypeIncome
	case kindLend, kindCollect:
		return txcategory.CategoryTypeDebt
	default:
		return txcategory.CategoryTypeExpense
	}
}

func (s *service) startAddFlow(ctx context.Context, client BotClient, chatID int64) error {
	if err := s.saveConv(ctx, chatID, &convState{Step: stepAmount}); err != nil {
		return err
	}
	return s.reply(ctx, client, chatID, "Nhập số tiền (vd: 50000, 50k). Gõ /cancel để hủy bất cứ lúc nào.")
}

func (s *service) advanceConv(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, state *convState, text string) error {
	switch state.Step {
	case stepAmount:
		return s.onAmount(ctx, client, chatID, userID, state, text)
	case stepKind:
		return s.onKind(ctx, client, chatID, userID, state, text)
	case stepWallet:
		return s.onWallet(ctx, client, chatID, userID, state, text)
	case stepCategory:
		return s.onCategory(ctx, client, chatID, userID, state, text)
	case stepLoan:
		return s.onLoan(ctx, client, chatID, state, text)
	case stepNote:
		return s.onNote(ctx, client, chatID, state, text)
	case stepConfirm:
		return s.onConfirm(ctx, client, chatID, userID, state, text)
	default:
		_ = s.cache.Delete(ctx, convKey(chatID))
		return s.reply(ctx, client, chatID, "Thao tác đã hết hạn, gõ /add để làm lại.")
	}
}

func (s *service) onAmount(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, state *convState, text string) error {
	amount, err := parseAmount(text)
	if err != nil {
		return s.reply(ctx, client, chatID, "Số tiền chưa đúng (vd: 50000, 50k). Nhập lại hoặc /cancel để hủy.")
	}
	state.Amount = amount
	state.Step = stepKind
	if err := s.saveConv(ctx, chatID, state); err != nil {
		return err
	}
	_ = userID
	return s.reply(ctx, client, chatID, "Loại giao dịch?\n1. Chi\n2. Thu\n3. Cho vay\n4. Thu nợ")
}

func (s *service) onKind(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, state *convState, text string) error {
	switch strings.TrimSpace(text) {
	case "1":
		state.Kind = kindExpense
	case "2":
		state.Kind = kindIncome
	case "3":
		state.Kind = kindLend
	case "4":
		state.Kind = kindCollect
	default:
		return s.reply(ctx, client, chatID, "Chọn 1 (Chi), 2 (Thu), 3 (Cho vay) hoặc 4 (Thu nợ).")
	}

	wallets, _, err := s.wallets.GetAllByUserID(ctx, userID, 1, maxListOptions)
	if err != nil {
		return err
	}
	if len(wallets) == 0 {
		_ = s.cache.Delete(ctx, convKey(chatID))
		return s.reply(ctx, client, chatID, "Bạn chưa có ví nào. Tạo ví trong app rồi gõ /add lại nhé.")
	}
	state.Wallets = state.Wallets[:0]
	var b strings.Builder
	b.WriteString("Chọn ví:\n")
	for i, w := range wallets {
		state.Wallets = append(state.Wallets, listOption{ID: w.ID.String(), Label: w.Name})
		fmt.Fprintf(&b, "%d. %s — %s %s", i+1, w.Name, formatMoney(w.Amount), w.Currency)
		if w.IsDefault {
			b.WriteString(" ★")
		}
		if w.IsFrozen {
			b.WriteString(" 🔒")
		}
		b.WriteString("\n")
	}
	state.Step = stepWallet
	if err := s.saveConv(ctx, chatID, state); err != nil {
		return err
	}
	return s.reply(ctx, client, chatID, b.String())
}

func pickOption(options []listOption, text string) (listOption, error) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil || n < 1 || n > len(options) {
		return listOption{}, fmt.Errorf("chọn số từ 1 đến %d", len(options))
	}
	return options[n-1], nil
}

func (s *service) onWallet(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, state *convState, text string) error {
	picked, err := pickOption(state.Wallets, text)
	if err != nil {
		return s.reply(ctx, client, chatID, err.Error()+".")
	}
	state.WalletID = picked.ID

	catType := categoryTypeOf(state.Kind)
	filter := txcategory.CategoryFilter{Type: &catType}
	cats, _, err := s.cats.GetAllByUserID(ctx, userID, filter, 1, maxListOptions)
	if err != nil {
		return err
	}
	if len(cats) == 0 {
		_ = s.cache.Delete(ctx, convKey(chatID))
		return s.reply(ctx, client, chatID, "Chưa có nhóm nào cho loại này. Tạo nhóm trong app rồi gõ /add lại nhé.")
	}
	state.Categories = state.Categories[:0]
	var b strings.Builder
	b.WriteString("Chọn nhóm:\n")
	for i, c := range cats {
		label := c.Name
		state.Categories = append(state.Categories, listOption{ID: c.ID.String(), Label: label})
		fmt.Fprintf(&b, "%d. %s\n", i+1, label)
	}
	state.Step = stepCategory
	if err := s.saveConv(ctx, chatID, state); err != nil {
		return err
	}
	return s.reply(ctx, client, chatID, b.String())
}

func (s *service) onCategory(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, state *convState, text string) error {
	picked, err := pickOption(state.Categories, text)
	if err != nil {
		return s.reply(ctx, client, chatID, err.Error()+".")
	}
	state.CategoryID = picked.ID

	if state.Kind != kindCollect {
		state.Step = stepNote
		if err := s.saveConv(ctx, chatID, state); err != nil {
			return err
		}
		return s.reply(ctx, client, chatID, "Ghi chú (gửi /skip để bỏ qua):")
	}

	pending := txcategory.CategoryTypeDebt
	pendingStatus := transaction.DebtStatusPending
	txs, _, err := s.txs.GetAllByUserID(ctx, userID, transaction.TransactionFilter{
		Type: &pending, DebtStatus: &pendingStatus,
	}, 1, maxListOptions)
	if err != nil {
		return err
	}
	state.Loans = state.Loans[:0]
	var b strings.Builder
	b.WriteString("Thu nợ cho khoản nào?\n0. Không liên kết (khoản thu độc lập)\n")
	for _, tx := range txs {
		if tx.DebtDirection == nil || *tx.DebtDirection != transaction.DebtDirectionLend {
			continue
		}
		catName := ""
		if c, err := s.cats.GetByID(ctx, userID, tx.CategoryID); err == nil {
			catName = c.Name
		}
		label := fmt.Sprintf("%s %s · %s", formatMoney(tx.Amount), catName, tx.OccurredAt.Format("02/01"))
		if tx.Note != "" {
			label += " · " + tx.Note
		}
		state.Loans = append(state.Loans, listOption{ID: tx.ID.String(), Label: label})
		fmt.Fprintf(&b, "%d. %s\n", len(state.Loans), label)
	}
	state.Step = stepLoan
	if err := s.saveConv(ctx, chatID, state); err != nil {
		return err
	}
	return s.reply(ctx, client, chatID, b.String())
}

func (s *service) onLoan(ctx context.Context, client BotClient, chatID int64, state *convState, text string) error {
	if strings.TrimSpace(text) == "0" {
		state.RelatedID = ""
	} else {
		picked, err := pickOption(state.Loans, text)
		if err != nil {
			return s.reply(ctx, client, chatID, err.Error()+".")
		}
		state.RelatedID = picked.ID
	}
	state.Step = stepNote
	if err := s.saveConv(ctx, chatID, state); err != nil {
		return err
	}
	return s.reply(ctx, client, chatID, "Ghi chú (gửi /skip để bỏ qua):")
}

func (s *service) onNote(ctx context.Context, client BotClient, chatID int64, state *convState, text string) error {
	if strings.TrimSpace(text) != "/skip" {
		if len([]rune(text)) > 1000 {
			return s.reply(ctx, client, chatID, "Ghi chú tối đa 1000 ký tự, nhập lại hoặc /skip.")
		}
		state.Note = text
	}
	state.Step = stepConfirm
	if err := s.saveConv(ctx, chatID, state); err != nil {
		return err
	}
	return s.reply(ctx, client, chatID, s.confirmText(state)+"\nTrả lời: yes / no")
}

func (s *service) confirmText(state *convState) string {
	var b strings.Builder
	b.WriteString("Xác nhận giao dịch:\n")
	fmt.Fprintf(&b, "• Loại: %s\n", kindLabel(state.Kind))
	fmt.Fprintf(&b, "• Số tiền: %s\n", formatMoney(state.Amount))
	fmt.Fprintf(&b, "• Ví: %s\n", optionLabel(state.Wallets, state.WalletID))
	fmt.Fprintf(&b, "• Nhóm: %s\n", optionLabel(state.Categories, state.CategoryID))
	if state.RelatedID != "" {
		fmt.Fprintf(&b, "• Thu nợ cho: %s\n", optionLabel(state.Loans, state.RelatedID))
	}
	if state.Note != "" {
		fmt.Fprintf(&b, "• Ghi chú: %s\n", state.Note)
	}
	return b.String()
}

func optionLabel(options []listOption, id string) string {
	for _, o := range options {
		if o.ID == id {
			return o.Label
		}
	}
	return id
}

func (s *service) onConfirm(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, state *convState, text string) error {
	switch strings.ToLower(strings.TrimSpace(text)) {
	case "yes", "y", "co", "có", "ok":
		return s.createFromState(ctx, client, chatID, userID, state)
	case "no", "n", "không", "khong", "khong.":
		_ = s.cache.Delete(ctx, convKey(chatID))
		return s.reply(ctx, client, chatID, "Đã hủy, không lưu gì cả.")
	default:
		return s.reply(ctx, client, chatID, "Trả lời yes để lưu, no để hủy.")
	}
}

func (s *service) createFromState(ctx context.Context, client BotClient, chatID int64, userID uuid.UUID, state *convState) error {
	walletID, err := uuid.Parse(state.WalletID)
	if err != nil {
		_ = s.cache.Delete(ctx, convKey(chatID))
		return s.reply(ctx, client, chatID, "Ví đã chọn không còn hợp lệ, gõ /add để làm lại.")
	}
	categoryID, err := uuid.Parse(state.CategoryID)
	if err != nil {
		_ = s.cache.Delete(ctx, convKey(chatID))
		return s.reply(ctx, client, chatID, "Nhóm đã chọn không còn hợp lệ, gõ /add để làm lại.")
	}

	req := transaction.CreateTransactionRequest{
		WalletID:   walletID,
		CategoryID: categoryID,
		Amount:     state.Amount,
		Note:       state.Note,
	}
	switch state.Kind {
	case kindLend:
		d := transaction.DebtDirectionLend
		req.DebtDirection = &d
	case kindCollect:
		d := transaction.DebtDirectionCollect
		req.DebtDirection = &d
		if state.RelatedID != "" {
			relatedID, err := uuid.Parse(state.RelatedID)
			if err == nil {
				req.RelatedTransactionID = &relatedID
			}
		}
	}

	resp, err := s.txs.Create(ctx, userID, req)
	if err != nil {
		_ = s.cache.Delete(ctx, convKey(chatID))
		return s.reply(ctx, client, chatID, "Không lưu được: "+friendlyTxError(err))
	}
	_ = s.cache.Delete(ctx, convKey(chatID))

	msg := fmt.Sprintf("Đã lưu: %s %s vào %s.", signedPrefix(resp.SignedAmount)+formatMoney(abs(resp.SignedAmount)), kindLabel(state.Kind), optionLabel(state.Wallets, state.WalletID))
	if w, err := s.wallets.GetByID(ctx, userID, walletID); err == nil {
		msg += fmt.Sprintf("\nSố dư ví: %s %s.", formatMoney(w.Amount), w.Currency)
	}
	return s.reply(ctx, client, chatID, msg)
}

func signedPrefix(n int64) string {
	if n < 0 {
		return "-"
	}
	return "+"
}

func friendlyTxError(err error) string {
	msg := err.Error()
	switch msg {
	case "wallet is frozen", "token has been revoked":
		return "ví đang bị đóng băng."
	case "insufficient balance":
		return "số dư ví không đủ."
	case "wallet not found":
		return "ví không tồn tại."
	case "category not found":
		return "nhóm không tồn tại."
	default:
		return msg + "."
	}
}
