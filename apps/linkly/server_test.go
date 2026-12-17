package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/MatrixMagician/shipyard/apps/linkly/internal/store"
)

var discard = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestCreateAndResolve(t *testing.T) {
	srv := httptest.NewServer(newServer(store.NewMemory(), prometheus.NewRegistry(), discard))
	t.Cleanup(srv.Close)

	resp, err := http.Post(srv.URL+"/api/links", "application/json", strings.NewReader(`{"url":"https://example.com/a"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create: got %d, want 201", resp.StatusCode)
	}
	var created createResponse
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	redirect, err := client.Get(srv.URL + "/" + created.Code)
	if err != nil {
		t.Fatal(err)
	}
	redirect.Body.Close()
	if redirect.StatusCode != http.StatusFound || redirect.Header.Get("Location") != "https://example.com/a" {
		t.Fatalf("resolve: got %d %q", redirect.StatusCode, redirect.Header.Get("Location"))
	}
}

func TestRejectsBadInput(t *testing.T) {
	srv := httptest.NewServer(newServer(store.NewMemory(), prometheus.NewRegistry(), discard))
	t.Cleanup(srv.Close)

	for _, body := range []string{`not json`, `{"url":"ftp://x"}`, `{"url":"/relative"}`} {
		resp, err := http.Post(srv.URL+"/api/links", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("body %q: got %d, want 400", body, resp.StatusCode)
		}
	}

	resp, err := http.Get(srv.URL + "/missing")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("unknown code: got %d, want 404", resp.StatusCode)
	}
}

type downStore struct{ store.Store }

func (downStore) Ping(context.Context) error { return errors.New("connection refused") }

func TestReadinessFollowsStore(t *testing.T) {
	for name, tc := range map[string]struct {
		s    store.Store
		want int
	}{
		"store up":   {store.NewMemory(), http.StatusOK},
		"store down": {downStore{store.NewMemory()}, http.StatusServiceUnavailable},
	} {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewServer(newServer(tc.s, prometheus.NewRegistry(), discard))
			t.Cleanup(srv.Close)
			resp, err := http.Get(srv.URL + "/readyz")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != tc.want {
				t.Errorf("/readyz: got %d, want %d", resp.StatusCode, tc.want)
			}
		})
	}
}

type failingStore struct{ store.Store }

func (failingStore) Create(context.Context, string) (string, error) {
	return "", errors.New("insert failed")
}

func (failingStore) Resolve(context.Context, string) (string, error) {
	return "", errors.New("select failed")
}

func TestServerErrorsAreLogged(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	srv := httptest.NewServer(newServer(failingStore{store.NewMemory()}, prometheus.NewRegistry(), logger))
	t.Cleanup(srv.Close)

	resp, err := http.Post(srv.URL+"/api/links", "application/json", strings.NewReader(`{"url":"https://example.com"}`))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("create: got %d, want 500", resp.StatusCode)
	}
	resp, err = http.Get(srv.URL + "/abc")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("resolve: got %d, want 500", resp.StatusCode)
	}

	for _, want := range []string{`"level":"ERROR"`, `"route":"/api/links"`, `"err":"insert failed"`, `"route":"/{code}"`, `"err":"select failed"`} {
		if !strings.Contains(buf.String(), want) {
			t.Errorf("log missing %s:\n%s", want, buf.String())
		}
	}
}
