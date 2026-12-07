package telegram_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"chuongpl/quan-ly-chi-tieu/internal/features/telegram"

	"github.com/stretchr/testify/require"
)

func newFakeAPI(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *telegram.HTTPBotClient) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	return srv, telegram.NewHTTPBotClient(srv.URL, "test-token")
}

func writeAPIResult(t *testing.T, w http.ResponseWriter, result any) {
	t.Helper()
	raw, err := json.Marshal(result)
	require.NoError(t, err)
	w.Header().Set("Content-Type", "application/json")
	_, _ = w.Write([]byte(`{"ok":true,"result":` + string(raw) + `}`))
}

func TestClient_GetMe_Success(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/getMe", r.URL.Path)
		writeAPIResult(t, w, map[string]any{"id": 123, "username": "moneybot"})
	})

	id, username, err := client.GetMe(context.Background())
	require.NoError(t, err)
	require.Equal(t, int64(123), id)
	require.Equal(t, "moneybot", username)
}

func TestClient_GetMe_APIError(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
	})

	_, _, err := client.GetMe(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "Unauthorized")
}

func TestClient_SetWebhook_PayloadShape(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/setWebhook", r.URL.Path)
		require.Equal(t, http.MethodPost, r.Method)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, "https://example.com/api/v1/telegram/webhook", body["url"])
		require.Equal(t, "s3cr3t", body["secret_token"])
		require.Equal(t, true, body["drop_pending_updates"])
		require.Equal(t, []any{"message"}, body["allowed_updates"])
		writeAPIResult(t, w, true)
	})

	require.NoError(t, client.SetWebhook(context.Background(), "https://example.com/api/v1/telegram/webhook", "s3cr3t"))
}

func TestClient_SetWebhook_OmitsEmptySecret(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		_, present := body["secret_token"]
		require.False(t, present, "empty secret must be omitted, Telegram rejects it")
		writeAPIResult(t, w, true)
	})

	require.NoError(t, client.SetWebhook(context.Background(), "https://example.com/wh", ""))
}

func TestClient_DeleteWebhook_PostsDropPending(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/deleteWebhook", r.URL.Path)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, true, body["drop_pending_updates"])
		writeAPIResult(t, w, true)
	})

	require.NoError(t, client.DeleteWebhook(context.Background()))
}

func TestClient_GetWebhookInfo_Parses(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/bottest-token/getWebhookInfo", r.URL.Path)
		writeAPIResult(t, w, map[string]any{
			"url":                    "https://example.com/api/v1/telegram/webhook",
			"has_custom_certificate": false,
			"pending_update_count":   2,
		})
	})

	info, err := client.GetWebhookInfo(context.Background())
	require.NoError(t, err)
	require.Equal(t, "https://example.com/api/v1/telegram/webhook", info.URL)
	require.Equal(t, 2, info.PendingUpdateCount)
}

func TestClient_SendMessage_PostsJSON(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		require.Equal(t, float64(111), body["chat_id"])
		require.True(t, strings.Contains(body["text"].(string), "hello"))
		writeAPIResult(t, w, map[string]any{"message_id": 9, "chat": map[string]any{"id": 111}})
	})

	require.NoError(t, client.SendMessage(context.Background(), 111, "hello"))
}

func TestClient_HTTPError(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	})
	require.Error(t, client.SendMessage(context.Background(), 111, "hi"))
}
