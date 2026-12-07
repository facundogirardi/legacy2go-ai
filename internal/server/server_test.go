package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/facundogirardi/legacy2go-ai/internal/detect"
	"github.com/facundogirardi/legacy2go-ai/internal/translator"
)

type fakeTranslator struct {
	res translator.Result
	err error
}

func (f fakeTranslator) Translate(context.Context, translator.Request) (translator.Result, error) {
	return f.res, f.err
}

func do(t *testing.T, h http.Handler, method, path, body string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, strings.NewReader(body)))
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec, out
}

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestHealthz(t *testing.T) {
	rec, out := do(t, New(fakeTranslator{}, quiet), "GET", "/healthz", "")
	if rec.Code != http.StatusOK || out["status"] != "ok" {
		t.Fatalf("got %d %v", rec.Code, out)
	}
}

func TestDetect(t *testing.T) {
	body := `{"source":"//J1 JOB (A)\n//S1 EXEC PGM=SORT\n"}`
	rec, out := do(t, New(fakeTranslator{}, quiet), "POST", "/v1/detect", body)
	if rec.Code != http.StatusOK || out["language"] != "jcl" {
		t.Fatalf("got %d %v", rec.Code, out)
	}
}

func TestTranslate(t *testing.T) {
	ok := fakeTranslator{res: translator.Result{Language: detect.COBOL, GoCode: "package main\n", Formatted: true}}
	tests := []struct {
		name string
		tr   fakeTranslator
		body string
		want int
	}{
		{"ok", ok, `{"source":"x"}`, http.StatusOK},
		{"json inválido", ok, `{`, http.StatusBadRequest},
		{"campo desconocido", ok, `{"src":"x"}`, http.StatusBadRequest},
		{"vacío", fakeTranslator{err: translator.ErrEmptySource}, `{"source":""}`, http.StatusBadRequest},
		{"lenguaje desconocido", fakeTranslator{err: errors.New("no se pudo detectar")}, `{"source":"x"}`, http.StatusUnprocessableEntity},
		{"falla del modelo", fakeTranslator{res: translator.Result{Language: detect.COBOL}, err: errors.New("timeout")}, `{"source":"x"}`, http.StatusBadGateway},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec, _ := do(t, New(tt.tr, quiet), "POST", "/v1/translate", tt.body)
			if rec.Code != tt.want {
				t.Errorf("status = %d, quería %d (%s)", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}
