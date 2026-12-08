package whisperstub

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Options задаёт поведение заглушки whisper-server.
type Options struct {
	// Text — текст транскрипции, возвращаемый на /inference.
	Text string
	// Delay — искусственная задержка, имитирующая время инференса.
	Delay time.Duration
	// Language — язык по умолчанию в ответах (используется, если клиент
	// не передал language в форме).
	Language string
}

func (o Options) withDefaults() Options {
	if o.Text == "" {
		o.Text = "Это заглушка whisper-server. Транскрипция сгенерирована автоматически."
	}
	if o.Language == "" {
		o.Language = "ru"
	}
	return o
}

const (
	maxFormMemory = 64 << 20
	stubDuration  = 2.5
)

// NewHandler возвращает http.Handler с маршрутами whisper.cpp server:
// POST /inference и GET /health.
func NewHandler(opts Options) http.Handler {
	opts = opts.withDefaults()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("POST /inference", opts.inferenceHandler)
	return mux
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "OK")
}

func (o Options) inferenceHandler(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxFormMemory); err != nil {
		http.Error(w, "failed to parse multipart form: "+err.Error(), http.StatusBadRequest)
		return
	}

	file, _, err := r.FormFile("file")
	if err != nil {
		http.Error(w, "missing required form field: file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	responseFormat := strings.ToLower(strings.TrimSpace(r.FormValue("response_format")))
	if responseFormat == "" {
		responseFormat = "json"
	}

	translate := parseBoolFlag(r.FormValue("translate"))
	language := strings.TrimSpace(r.FormValue("language"))
	if language == "" {
		language = o.Language
	}
	task := "transcribe"
	respLanguage := language
	if translate {
		task = "translate"
		respLanguage = "en"
	}

	if !sleepCtx(r.Context(), o.Delay) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}

	writeResponse(w, responseFormat, response{
		Task:     task,
		Language: respLanguage,
		Text:     o.Text,
	})
}

type response struct {
	Task     string
	Language string
	Text     string
}

func writeResponse(w http.ResponseWriter, format string, resp response) {
	switch format {
	case "text":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, resp.Text)
	case "srt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, toSRT(resp))
	case "vtt":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		fmt.Fprint(w, toVTT(resp))
	case "verbose_json":
		writeJSON(w, verboseJSON(resp))
	case "json":
		writeJSON(w, whisperJSON(resp))
	default:
		http.Error(w, "unsupported response_format: "+format, http.StatusBadRequest)
	}
}

func writeJSON(w http.ResponseWriter, payload any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		http.Error(w, "failed to encode response: "+err.Error(), http.StatusInternalServerError)
	}
}

// whisperJSON повторяет формат whisper.cpp server: {"result": {...}}.
// Для транскрипции результат содержит transcription с сегментами,
// для перевода — плоское поле text.
func whisperJSON(resp response) map[string]any {
	result := map[string]any{
		"task":     resp.Task,
		"language": resp.Language,
		"duration": stubDuration,
	}
	if resp.Task == "translate" {
		result["text"] = resp.Text
	} else {
		result["transcription"] = []any{[]any{segment(resp.Text, 0, stubDuration)}}
	}
	return map[string]any{"result": result}
}

func verboseJSON(resp response) map[string]any {
	return map[string]any{
		"task":     resp.Task,
		"language": resp.Language,
		"duration": stubDuration,
		"text":     resp.Text,
		"segments": []any{segment(resp.Text, 0, stubDuration)},
	}
}

func segment(text string, from, to float64) map[string]any {
	return map[string]any{
		"timestamps": map[string]float64{"from": from, "to": to},
		"offsets":    map[string]float64{"from": from * 100, "to": to * 100},
		"text":       text,
	}
}

func toSRT(resp response) string {
	return fmt.Sprintf("1\n%s --> %s\n%s\n\n",
		formatTimestamp(fromSec(0), ','), formatTimestamp(fromSec(stubDuration), ','), resp.Text)
}

func toVTT(resp response) string {
	return fmt.Sprintf("WEBVTT\n\n%s --> %s\n%s\n",
		formatTimestamp(fromSec(0), '.'), formatTimestamp(fromSec(stubDuration), '.'), resp.Text)
}

func fromSec(sec float64) time.Duration {
	return time.Duration(sec * float64(time.Second))
}

func formatTimestamp(d time.Duration, msSep byte) string {
	d = d.Round(time.Millisecond)
	h := d / time.Hour
	d -= h * time.Hour
	m := d / time.Minute
	d -= m * time.Minute
	s := d / time.Second
	ms := (d - s*time.Second) / time.Millisecond
	return fmt.Sprintf("%02d:%02d:%02d%c%03d", h, m, s, msSep, ms)
}

func parseBoolFlag(value string) bool {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "1", "true", "on", "yes":
		return true
	}
	return false
}

// sleepCtx спит duration или отменяется контекстом.
// Возвращает false, если сон прерван отменой контекста.
func sleepCtx(ctx context.Context, duration time.Duration) bool {
	if duration <= 0 {
		return true
	}
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
