// Package server expone el traductor como API HTTP (pensada para Cloud Run).
package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/facundogirardi/legacy2go-ai/internal/detect"
	"github.com/facundogirardi/legacy2go-ai/internal/translator"
)

// Translator es lo que el servidor necesita del paquete translator.
type Translator interface {
	Translate(ctx context.Context, req translator.Request) (translator.Result, error)
}

// New arma el router con todos los endpoints.
func New(t Translator, log *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /v1/detect", handleDetect)
	mux.HandleFunc("POST /v1/translate", handleTranslate(t))
	return logging(log, mux)
}

type detectReq struct {
	Source string `json:"source"`
}

func handleDetect(w http.ResponseWriter, r *http.Request) {
	var req detectReq
	if !decode(w, r, &req) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]detect.Language{"language": detect.Detect(req.Source)})
}

func handleTranslate(t Translator) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req translator.Request
		if !decode(w, r, &req) {
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
		defer cancel()
		res, err := t.Translate(ctx, req)
		switch {
		case errors.Is(err, translator.ErrEmptySource):
			writeError(w, http.StatusBadRequest, err)
		case err != nil && res.Language == "":
			writeError(w, http.StatusUnprocessableEntity, err)
		case err != nil:
			writeError(w, http.StatusBadGateway, err)
		default:
			writeJSON(w, http.StatusOK, res)
		}
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, translator.MaxSourceBytes+4096)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, errors.New("JSON inválido: "+err.Error()))
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

// logging registra cada request en JSON (formato que entiende Cloud Logging).
func logging(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		log.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", rec.status,
			"duration_ms", time.Since(start).Milliseconds(),
		)
	})
}
