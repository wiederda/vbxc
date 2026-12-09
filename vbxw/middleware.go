package vbxw

import (
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"time"
)

// Recover fängt Paniken aus nachfolgenden Handlern ab, protokolliert sie mit
// Aufrufstapel und antwortet mit 500, sofern noch keine Antwort begonnen hat.
func Recover(logger *slog.Logger) Middleware {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			recorder := &responseRecorder{ResponseWriter: w, status: http.StatusOK}
			defer func() {
				value := recover()
				if value == nil {
					return
				}
				if value == http.ErrAbortHandler {
					panic(value)
				}
				logger.Error("Panik im Handler",
					"method", r.Method,
					"path", r.URL.Path,
					"panic", value,
					"stack", string(debug.Stack()))
				if !recorder.wroteHeader {
					Error(recorder, r, http.StatusInternalServerError)
				}
			}()
			next.ServeHTTP(recorder, r)
		})
	}
}

// LogRequests protokolliert Methode, Pfad, Status, Größe und Dauer jeder
// Anfrage.
func LogRequests(logger *slog.Logger) Middleware {
	if logger == nil {
		logger = slog.Default()
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			recorder := &responseRecorder{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(recorder, r)
			logger.Info("Anfrage",
				"method", r.Method,
				"path", r.URL.RequestURI(),
				"status", recorder.status,
				"bytes", recorder.bytes,
				"duration", time.Since(start),
				"remote", clientIP(r.RemoteAddr))
		})
	}
}

// clientIP entfernt den Port aus einer Absenderadresse.
func clientIP(remote string) string {
	if remote == "" {
		return ""
	}
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		return remote
	}
	return host
}

// responseRecorder merkt sich Status und Größe der Antwort.
type responseRecorder struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (r *responseRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *responseRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	n, err := r.ResponseWriter.Write(data)
	r.bytes += int64(n)
	return n, err
}

// Unwrap gibt den ursprünglichen Writer für http.ResponseController frei.
func (r *responseRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// Flush reicht Flush an den ursprünglichen Writer weiter. Ein Flush vor dem
// ersten Schreiben legt den Status 200 fest.
func (r *responseRecorder) Flush() {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	if flusher, ok := r.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}
