package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestTheCandlesAreAskedForWithTheTokenAndTheirETag(t *testing.T) {
	c, seen, _ := server(t, http.StatusOK, `{"days":14,"markets":[]}`, map[string]string{"ETag": `"c-2"`})

	body, etag, err := c.Candles(context.Background(), `"c-1"`)

	if err != nil || string(body) != `{"days":14,"markets":[]}` || etag != `"c-2"` {
		t.Fatalf("Candles = %q, %q, %v", body, etag, err)
	}
	if seen.Method != "GET" || seen.URL.Path != "/api/v1/companion/candles" || seen.URL.RawQuery != "" {
		t.Errorf("asked %s %s?%s", seen.Method, seen.URL.Path, seen.URL.RawQuery)
	}
	if seen.Header.Get("Authorization") != "Bearer gf_secret" || seen.Header.Get("If-None-Match") != `"c-1"` {
		t.Errorf("headers = %v", seen.Header)
	}
}

func TestUnchangedCandlesAreNotModified(t *testing.T) {
	c, _, _ := server(t, http.StatusNotModified, "", nil)
	if body, etag, err := c.Candles(context.Background(), `"c-1"`); !errors.Is(err, ErrNotModified) || body != nil || etag != `"c-1"` {
		t.Fatalf("Candles = %q, %q, %v", body, etag, err)
	}
}

func TestAServerWithoutTheCandlesSaysSo(t *testing.T) {
	c, _, _ := server(t, http.StatusNotFound, `{"status":"not found"}`, nil)
	if _, _, err := c.Candles(context.Background(), ""); !errors.Is(err, ErrNoCandles) {
		t.Fatalf("err = %v, want ErrNoCandles", err)
	}
}

func TestCandlesWhilePricesLoadAreTriedAgainAfterTheServersWait(t *testing.T) {
	c, _, _ := server(t, http.StatusServiceUnavailable, `{"status":"prices loading"}`, map[string]string{"Retry-After": "15"})

	_, _, err := c.Candles(context.Background(), "")

	if !Retryable(err) || RetryAfter(err) != 15*time.Second {
		t.Fatalf("err = %v (retryable %v, after %s)", err, Retryable(err), RetryAfter(err))
	}
}

func TestTheCandlesAreRefusedAsPricesAre(t *testing.T) {
	c, _, _ := server(t, http.StatusUnauthorized, `{"status":"unknown token"}`, nil)
	if _, _, err := c.Candles(context.Background(), ""); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("401: err = %v", err)
	}
	c, _, _ = server(t, http.StatusForbidden, `{"status":"suspended"}`, nil)
	var forbidden *ForbiddenError
	if _, _, err := c.Candles(context.Background(), ""); !errors.As(err, &forbidden) {
		t.Errorf("403: err = %v", err)
	}
	c, _, _ = server(t, http.StatusOK, strings.Repeat(" ", candlesLimit+1), nil)
	if _, _, err := c.Candles(context.Background(), ""); err == nil {
		t.Error("an answer over the limit is not the candles")
	}
}
