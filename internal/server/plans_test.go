package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestThePlansAreAskedForWithTheTokenAndTheirETag(t *testing.T) {
	c, seen, _ := server(t, http.StatusOK, `{"characters":[]}`, map[string]string{"ETag": `"p-2"`})

	body, etag, err := c.Plans(context.Background(), `"p-1"`)

	if err != nil || string(body) != `{"characters":[]}` || etag != `"p-2"` {
		t.Fatalf("Plans = %q, %q, %v", body, etag, err)
	}
	if seen.Method != "GET" || seen.URL.Path != "/api/v1/companion/plans" || seen.URL.RawQuery != "" {
		t.Errorf("asked %s %s?%s", seen.Method, seen.URL.Path, seen.URL.RawQuery)
	}
	if seen.Header.Get("Authorization") != "Bearer gf_secret" || seen.Header.Get("If-None-Match") != `"p-1"` {
		t.Errorf("headers = %v", seen.Header)
	}
}

func TestUnchangedPlansAreNotModified(t *testing.T) {
	c, _, _ := server(t, http.StatusNotModified, "", nil)
	if body, etag, err := c.Plans(context.Background(), `"p-1"`); !errors.Is(err, ErrNotModified) || body != nil || etag != `"p-1"` {
		t.Fatalf("Plans = %q, %q, %v", body, etag, err)
	}
}

func TestAServerWithoutThePlansSaysSo(t *testing.T) {
	c, _, _ := server(t, http.StatusNotFound, `{"reason":"not found"}`, nil)
	if _, _, err := c.Plans(context.Background(), ""); !errors.Is(err, ErrNoPlans) {
		t.Fatalf("err = %v, want ErrNoPlans", err)
	}
}

func TestPlansWhilePricesLoadAreTriedAgainAfterTheServersWait(t *testing.T) {
	c, _, _ := server(t, http.StatusServiceUnavailable, `{"status":"prices loading"}`, map[string]string{"Retry-After": "15"})

	_, _, err := c.Plans(context.Background(), "")

	if !Retryable(err) || RetryAfter(err) != 15*time.Second || errors.Is(err, ErrPlansNotSetUp) {
		t.Fatalf("err = %v (retryable %v, after %s)", err, Retryable(err), RetryAfter(err))
	}
}

func TestAServerWithoutAPlannerIsNotAskedAgainSooner(t *testing.T) {
	c, _, _ := server(t, http.StatusServiceUnavailable, `{"status":"not set up"}`, nil)

	_, _, err := c.Plans(context.Background(), "")

	if !errors.Is(err, ErrPlansNotSetUp) || Retryable(err) {
		t.Fatalf("err = %v (retryable %v), want ErrPlansNotSetUp and not retryable", err, Retryable(err))
	}
}

func TestThePlansAreRefusedAsPricesAre(t *testing.T) {
	c, _, _ := server(t, http.StatusUnauthorized, `{"reason":"unknown token"}`, nil)
	if _, _, err := c.Plans(context.Background(), ""); !errors.Is(err, ErrUnauthorized) {
		t.Errorf("401: err = %v", err)
	}
	c, _, _ = server(t, http.StatusForbidden, `{"reason":"suspended"}`, nil)
	var forbidden *ForbiddenError
	if _, _, err := c.Plans(context.Background(), ""); !errors.As(err, &forbidden) {
		t.Errorf("403: err = %v", err)
	}
	c, _, _ = server(t, http.StatusOK, strings.Repeat(" ", plansLimit+1), nil)
	if _, _, err := c.Plans(context.Background(), ""); err == nil {
		t.Error("an answer over the limit is not the plans")
	}
}
