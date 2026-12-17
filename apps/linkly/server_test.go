package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/MatrixMagician/shipyard/apps/linkly/internal/store"
)

func TestCreateAndResolve(t *testing.T) {
	srv := httptest.NewServer(newServer(store.NewMemory(), prometheus.NewRegistry()))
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
	srv := httptest.NewServer(newServer(store.NewMemory(), prometheus.NewRegistry()))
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
