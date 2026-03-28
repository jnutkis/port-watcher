package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestNewAppMuxRoutesAPIWithoutStrippingPrefix(t *testing.T) {
	api := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ports" {
			t.Fatalf("api handler saw path %q, want /api/ports", r.URL.Path)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("api-ok"))
	})

	static := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("static-ok"))
	})

	mux := newAppMux(api, static)

	req := httptest.NewRequest(http.MethodGet, "/api/ports", nil)
	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
	if got := rr.Body.String(); got != "api-ok" {
		t.Fatalf("body=%q, want api-ok", got)
	}

	rootReq := httptest.NewRequest(http.MethodGet, "/", nil)
	rootRR := httptest.NewRecorder()
	mux.ServeHTTP(rootRR, rootReq)
	if rootRR.Code != http.StatusOK {
		t.Fatalf("root status=%d body=%s", rootRR.Code, rootRR.Body.String())
	}
	if got := rootRR.Body.String(); got == "" || got == "static-ok" {
		t.Fatalf("root body did not look like index html: %q", got)
	}
}
