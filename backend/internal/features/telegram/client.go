package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// BotClient is the subset of the Telegram Bot API the chatbot needs.
// HTTPBotClient is the production implementation; tests fake this.
type BotClient interface {
	GetMe(ctx context.Context) (id int64, username string, err error)
	GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error)
	SendMessage(ctx context.Context, chatID int64, text string) error
}

type HTTPBotClient struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewHTTPBotClient(apiBase, token string) *HTTPBotClient {
	return &HTTPBotClient{
		baseURL: apiBase,
		token:   token,
		httpClient: &http.Client{
			Timeout: 70 * time.Second,
		},
	}
}

func (c *HTTPBotClient) endpoint(method string) string {
	return c.baseURL + "/bot" + c.token + "/" + method
}

func (c *HTTPBotClient) do(ctx context.Context, httpMethod, apiMethod string, query url.Values, body any, out any) error {
	var reqBody io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reqBody = bytes.NewReader(raw)
	}

	endpoint := c.endpoint(apiMethod)
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, httpMethod, endpoint, reqBody)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram api %s: http %d: %s", apiMethod, resp.StatusCode, string(raw))
	}

	var envelope apiResponse[json.RawMessage]
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return err
	}
	if !envelope.OK {
		return fmt.Errorf("telegram api %s: %s", apiMethod, envelope.Description)
	}
	if out != nil {
		return json.Unmarshal(envelope.Result, out)
	}
	return nil
}

func (c *HTTPBotClient) GetMe(ctx context.Context) (int64, string, error) {
	var info botInfo
	if err := c.do(ctx, http.MethodGet, "getMe", nil, nil, &info); err != nil {
		return 0, "", err
	}
	return info.ID, info.Username, nil
}

func (c *HTTPBotClient) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	query := url.Values{}
	if offset > 0 {
		query.Set("offset", strconv.FormatInt(offset, 10))
	}
	query.Set("timeout", strconv.Itoa(timeoutSec))
	query.Set("allowed_updates", `["message"]`)

	var updates updatesResult
	if err := c.do(ctx, http.MethodGet, "getUpdates", query, nil, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

func (c *HTTPBotClient) SendMessage(ctx context.Context, chatID int64, text string) error {
	var sent sentMessage
	return c.do(ctx, http.MethodPost, "sendMessage", nil, map[string]any{
		"chat_id": chatID,
		"text":    text,
	}, &sent)
}
