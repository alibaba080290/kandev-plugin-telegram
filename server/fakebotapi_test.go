package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestFakeBotAPI_WireContract(t *testing.T) {
	api := newFakeBotAPI()
	post := func(method, body string) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		api.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/bot"+testToken+"/"+method, strings.NewReader(body)))
		return w
	}

	api.queueUpdates(privateText(17, 42, "/aide"))
	api.queueFault("sendMessage", fakeBotFault{status: http.StatusTooManyRequests, retryAfter: 3})
	require.Equal(t, http.StatusOK, post("getMe", "").Code)
	require.Contains(t, post("getUpdates", "{}").Body.String(), "17")
	require.JSONEq(t, "{\"ok\":true,\"result\":[]}", post("getUpdates", "{}").Body.String())
	message := "{\"chat_id\":42,\"text\":\"Bonjour\"}"
	limited := post("sendMessage", message)
	require.Equal(t, http.StatusTooManyRequests, limited.Code)
	var result tgResponse
	require.NoError(t, json.Unmarshal(limited.Body.Bytes(), &result))
	require.Equal(t, 3, result.Parameters.RetryAfter)
	require.Contains(t, post("sendMessage", message).Body.String(), "message_id")
	require.Equal(t, http.StatusOK, post("answerCallbackQuery", "{}").Code)
	require.Equal(t, http.StatusOK, post("setMyCommands", "{}").Code)
	require.Equal(t, http.StatusBadRequest, post("sendMessage", "{").Code)
	require.Equal(t, http.StatusNotFound, post("unknown", "{}").Code)
	require.Equal(t, []string{"getMe", "getUpdates", "getUpdates", "sendMessage", "sendMessage",
		"answerCallbackQuery", "setMyCommands"}, api.methods())
	require.Len(t, api.messages(), 1)
	require.Equal(t, "Bonjour", api.messages()[0].Text)
}

func TestFakeBotAPI_WaitsForRequestCancellation(t *testing.T) {
	api := newFakeBotAPI()
	started := make(chan struct{})
	api.queueFault("getMe", fakeBotFault{waitForCancel: started})
	req := httptest.NewRequest(http.MethodPost, "/bot"+testToken+"/getMe", nil)
	ctx, cancel := context.WithCancel(req.Context())
	defer cancel()

	done := make(chan struct{})
	go func() {
		defer close(done)
		api.ServeHTTP(httptest.NewRecorder(), req.WithContext(ctx))
	}()
	select {
	case <-started:
	case <-done:
		t.Fatal("delayed response returned before the request was canceled")
	case <-time.After(5 * time.Second):
		t.Fatal("delayed request never reached the fake")
	}
	cancel()
	<-done
}

// fakeBotAPI replays batches verbatim, including older offsets when a
// scenario needs to test redelivery. Each mutation is safe across HTTP calls.
type fakeBotAPI struct {
	mu      sync.Mutex
	batches [][]tgUpdate
	faults  map[string][]fakeBotFault
	calls   []fakeBotCall
	sent    []tgMessage
}

type fakeBotFault struct {
	status        int
	retryAfter    int
	waitForCancel chan struct{}
	disconnect    bool
}

type fakeBotCall struct {
	Method      string
	ChatID      int64  `json:"chat_id"`
	Text        string `json:"text"`
	Offset      int64  `json:"offset"`
	CallbackID  string `json:"callback_query_id"`
	ReplyMarkup struct {
		InlineKeyboard [][]tgInlineButton `json:"inline_keyboard"`
	} `json:"reply_markup"`
	ReplyParameters struct {
		MessageID int64 `json:"message_id"`
	} `json:"reply_parameters"`
	Commands []tgBotCommand `json:"commands"`
}

func newFakeBotAPI() *fakeBotAPI {
	return &fakeBotAPI{faults: make(map[string][]fakeBotFault)}
}

func (a *fakeBotAPI) queueUpdates(updates ...tgUpdate) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.batches = append(a.batches, updates)
}

func (a *fakeBotAPI) queueFault(method string, fault fakeBotFault) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.faults[method] = append(a.faults[method], fault)
}

func (a *fakeBotAPI) recorded() []fakeBotCall {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]fakeBotCall(nil), a.calls...)
}

func (a *fakeBotAPI) methods() []string {
	calls := a.recorded()
	methods := make([]string, 0, len(calls))
	for _, call := range calls {
		methods = append(methods, call.Method)
	}
	return methods
}

func (a *fakeBotAPI) messages() []tgMessage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]tgMessage(nil), a.sent...)
}

func (a *fakeBotAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	method, ok := strings.CutPrefix(r.URL.Path, "/bot"+testToken+"/")
	if !ok || r.Method != http.MethodPost {
		writeFakeBotReply(w, http.StatusNotFound, nil, 0)
		return
	}
	switch method {
	case "getMe", "getUpdates", "sendMessage", "answerCallbackQuery", "setMyCommands":
	default:
		writeFakeBotReply(w, http.StatusNotFound, nil, 0)
		return
	}

	var call fakeBotCall
	if err := json.NewDecoder(r.Body).Decode(&call); err != nil && err != io.EOF {
		writeFakeBotReply(w, http.StatusBadRequest, nil, 0)
		return
	}
	call.Method = method
	result, fault := a.process(call)
	switch {
	case fault.disconnect:
		conn, _, err := http.NewResponseController(w).Hijack()
		if err == nil {
			_ = conn.Close()
			return
		}
		writeFakeBotReply(w, http.StatusInternalServerError, nil, 0)
	case fault.waitForCancel != nil:
		close(fault.waitForCancel)
		<-r.Context().Done()
	case fault.status != 0:
		writeFakeBotReply(w, fault.status, nil, fault.retryAfter)
	default:
		writeFakeBotReply(w, http.StatusOK, result, 0)
	}
}

func (a *fakeBotAPI) process(call fakeBotCall) (any, fakeBotFault) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.calls = append(a.calls, call)
	if faults := a.faults[call.Method]; len(faults) > 0 {
		a.faults[call.Method] = faults[1:]
		return nil, faults[0]
	}
	switch call.Method {
	case "getMe":
		return tgUser{ID: 1, IsBot: true, FirstName: "Bot de recette", Username: "kandev_bot"}, fakeBotFault{}
	case "getUpdates":
		if len(a.batches) == 0 {
			return []tgUpdate{}, fakeBotFault{}
		}
		batch := a.batches[0]
		a.batches = a.batches[1:]
		return batch, fakeBotFault{}
	case "sendMessage":
		msg := tgMessage{
			MessageID: int64(len(a.sent) + 1),
			Chat:      tgChat{ID: call.ChatID, Type: "private"},
			Date:      1,
			Text:      call.Text,
		}
		msg.ReplyMarkup.InlineKeyboard = call.ReplyMarkup.InlineKeyboard
		a.sent = append(a.sent, msg)
		return msg, fakeBotFault{}
	default:
		return true, fakeBotFault{}
	}
}

func writeFakeBotReply(w http.ResponseWriter, status int, result any, retryAfter int) {
	body := map[string]any{"ok": status == http.StatusOK}
	if status == http.StatusOK {
		body["result"] = result
	} else {
		body["error_code"] = status
		body["description"] = http.StatusText(status)
		if retryAfter > 0 {
			body["parameters"] = map[string]int{"retry_after": retryAfter}
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
