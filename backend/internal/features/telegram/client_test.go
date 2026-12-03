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

func TestClient_GetUpdates_QueryShape(t *testing.T) {
	_, client := newFakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "42", r.URL.Query().Get("offset"))
		require.Equal(t, "30", r.URL.Query().Get("timeout"))
		writeAPIResult(t, w, []any{
			map[string]any{
				"update_id": 42,
				"message": map[string]any{
					"message_id": 7,
					"from":       map[string]any{"id": 111, "username": "alice"},
					"chat":       map[string]any{"id": 111},
					"text":       "/wallets",
				},
			},
		})
	})

	updates, err := client.GetUpdates(context.Background(), 42, 30)
	require.NoError(t, err)
	require.Len(t, updates, 1)
	require.Equal(t, int64(42), updates[0].UpdateID)
	require.Equal(t, "/wallets", updates[0].Message.Text)
	require.Equal(t, "alice", updates[0].Message.From.Username)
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
