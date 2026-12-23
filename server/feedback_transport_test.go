package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type feedbackRoundTrip func(*http.Request) (*http.Response, error)

func (f feedbackRoundTrip) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestSendMessageIDFromPlainTextFallback(t *testing.T) {
	responses := []string{
		`{"ok":false,"error_code":400,"description":"invalid markup"}`,
		`{"ok":true,"result":{"message_id":314}}`,
	}
	attempt := 0
	client := &httpTelegram{
		baseURL: telegramAPIBase,
		clock:   newFakeClock(),
		http: &http.Client{Transport: feedbackRoundTrip(func(req *http.Request) (*http.Response, error) {
			require.Less(t, attempt, len(responses))
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			if attempt == 0 {
				require.Contains(t, string(body), "reply_markup")
			} else {
				require.NotContains(t, string(body), "reply_markup")
			}
			res := responses[attempt]
			attempt++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(res))}, nil
		})},
	}
	b := &bot{tg: client}
	id, degraded, err := b.sendWithFallbackID(context.Background(), 42, outMessage{
		Text: "Exemple", Buttons: []linkButton{{Text: "Choix", Data: "exemple"}},
	}, 0)
	require.NoError(t, err)
	require.Error(t, degraded)
	require.Equal(t, int64(314), id)
	require.Equal(t, 2, attempt)
}
