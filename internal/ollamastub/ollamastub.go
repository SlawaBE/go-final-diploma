package ollamastub

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Options задаёт поведение заглушки ollama.
type Options struct {
	// Summary — текст выжимки, возвращаемый на /api/chat.
	Summary string
	// Delay — искусственная задержка, имитирующая время инференса.
	Delay time.Duration
	// Model — модель, эхом возвращаемая в ответах (используется, если клиент
	// не передал model в запросе).
	Model string
}

func (o Options) withDefaults() Options {
	if o.Summary == "" {
		o.Summary = "Это заглушка ollama. Выжимка сгенерирована автоматически."
	}
	if o.Model == "" {
		o.Model = "stub-model"
	}
	return o
}

const maxRequestBodySize = 64 << 20

// chatMessage — сообщение в формате Ollama /api/chat.
type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   *bool         `json:"stream"`
}

type chatResponse struct {
	Model      string      `json:"model"`
	CreatedAt  time.Time   `json:"created_at"`
	Done       bool        `json:"done"`
	DoneReason string      `json:"done_reason"`
	Message    chatMessage `json:"message"`
}

// NewHandler возвращает http.Handler с маршрутами Ollama:
// POST /api/chat и GET /health.
func NewHandler(opts Options) http.Handler {
	opts = opts.withDefaults()

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", healthHandler)
	mux.HandleFunc("POST /api/chat", opts.chatHandler)
	return mux
}

func healthHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "OK")
}

func (o Options) chatHandler(w http.ResponseWriter, r *http.Request) {
	var req chatRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxRequestBodySize)).Decode(&req); err != nil {
		http.Error(w, "failed to decode request: "+err.Error(), http.StatusBadRequest)
		return
	}

	if len(req.Messages) == 0 {
		http.Error(w, "messages is required", http.StatusBadRequest)
		return
	}
	// Стриминг не поддерживается: клиент суммаризации всегда шлёт stream=false.
	if req.Stream != nil && *req.Stream {
		http.Error(w, "streaming is not supported by stub", http.StatusBadRequest)
		return
	}

	model := req.Model
	if model == "" {
		model = o.Model
	}

	if !sleepCtx(r.Context(), o.Delay) {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(chatResponse{
		Model:      model,
		CreatedAt:  time.Now(),
		Done:       true,
		DoneReason: "stop",
		Message:    chatMessage{Role: "assistant", Content: o.Summary},
	}); err != nil {
		http.Error(w, "failed to encode response: "+err.Error(), http.StatusInternalServerError)
	}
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
