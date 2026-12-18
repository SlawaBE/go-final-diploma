package processor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
	"github.com/SlawaBE/go-final-diploma/internal/model"
)

const (
	ollamaChatPath     = "/api/chat"
	ollamaAttempts     = 3
	ollamaRetryBackoff = time.Second
	ollamaRequestTTL   = 2 * time.Minute
	maxSummarySize     = 1 << 20
	ollamaTemperature  = 0.3
	ollamaSystemPrompt = `Ты — ассистент, который делает точное и структурированное резюме транскрипции аудио.
Тебе передают заголовок встречи, описание (если заполнено) и транскрипцию.

Задача — составить краткое связное резюме встречи: основная тема обсуждения,
ключевые решения и договорённости, названные следующие шаги и ответственные
(если они прозвучали).

Правила:
- Резюме всегда на русском языке, независимо от языка транскрипции.
- Учитывай заголовок и описание, но не выдавай их за обсуждавшиеся на встрече.
- Если содержание транскрипции расходится с заголовком/описанием, приоритет у
  транскрипции; при необходимости отметь расхождение одной фразой.
- Не выдумывай сведения, которых нет в переданных материалах.

Формат:
- Основной текст — один-два абзаца.
- Решения и следующие шаги можно оформить отдельным маркированным списком
  (только они), остальное — связным текстом.
- Без вступлений вида «Вот резюме», без вопросов и предложений помощи в конце.

Если транскрипция не содержит осмысленного обсуждения (только шумы, обрывки
фраз, приветствия без содержания) — прямо скажи об этом одной фразой.`
)

// meetingContentSource отдаёт данные встречи для суммаризации.
// Реализуется MeetingRepository.
type meetingContentSource interface {
	GetTranscriptByMeeting(ctx context.Context, id uint64) (*model.MeetingTranscriptEntity, error)
	GetMeetingMetaByID(ctx context.Context, id uint64) (string, *string, error)
}

// OllamaSummarizer отправляет транскрипцию встречи на инстанс Ollama
// (POST /api/chat) и возвращает краткую выжимку.
type OllamaSummarizer struct {
	repo       meetingContentSource
	server     string
	model      string
	client     *http.Client
	attempts   int
	backoff    time.Duration
	reqTimeout time.Duration
}

func NewOllamaSummarizer(repo meetingContentSource, serverURL, modelName string) *OllamaSummarizer {
	return &OllamaSummarizer{
		repo:       repo,
		server:     strings.TrimRight(serverURL, "/"),
		model:      modelName,
		client:     &http.Client{},
		attempts:   ollamaAttempts,
		backoff:    ollamaRetryBackoff,
		reqTimeout: ollamaRequestTTL,
	}
}

type ollamaChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatRequest struct {
	Model    string              `json:"model"`
	Messages []ollamaChatMessage `json:"messages"`
	Stream   bool                `json:"stream"`
	Think    bool                `json:"think"`
	Options  struct {
		Temperature float64 `json:"temperature"`
	} `json:"options"`
}

type ollamaChatResponse struct {
	Message struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	} `json:"message"`
}

func (s *OllamaSummarizer) Summarize(ctx context.Context, meetingID uint64) (string, error) {
	transcript, err := s.repo.GetTranscriptByMeeting(ctx, meetingID)
	if err != nil {
		return "", fmt.Errorf("get transcript: %w", err)
	}
	if transcript == nil || transcript.FullText == "" {
		return "", fmt.Errorf("transcript of meeting %d is empty", meetingID)
	}

	title, description, err := s.repo.GetMeetingMetaByID(ctx, meetingID)
	if err != nil {
		return "", fmt.Errorf("get meeting meta: %w", err)
	}

	userPrompt := buildUserPrompt(title, description, transcript.FullText)

	var lastErr error
	for attempt := 1; attempt <= s.attempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(s.backoff):
			}
		}

		summary, err := s.chat(ctx, userPrompt)
		if err == nil {
			return summary, nil
		}
		if ctx.Err() != nil {
			return "", ctx.Err()
		}

		lastErr = err
		logger.Log.Warn(
			"ollama chat failed",
			"meetingID", meetingID,
			"attempt", attempt,
			logger.Err(err),
		)
	}

	return "", fmt.Errorf("summarize meeting %d: %w", meetingID, lastErr)
}

// chat выполняет один запрос к Ollama с отдельным таймаутом:
// суммаризация LLM может занимать минуты.
func (s *OllamaSummarizer) chat(ctx context.Context, userPrompt string) (string, error) {
	body, err := buildChatRequest(s.model, userPrompt)
	if err != nil {
		return "", err
	}

	reqCtx, cancel := context.WithTimeout(ctx, s.reqTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, s.server+ollamaChatPath, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() {
		logClose("ollama response body", resp.Body.Close())
	}()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama server returned status %d", resp.StatusCode)
	}

	return decodeChatResponse(resp.Body)
}

func buildChatRequest(modelName, userPrompt string) ([]byte, error) {
	payload := ollamaChatRequest{
		Model:  modelName,
		Stream: false,
		Think:  false,
		Messages: []ollamaChatMessage{
			{Role: "system", Content: ollamaSystemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}
	payload.Options.Temperature = ollamaTemperature

	return json.Marshal(payload)
}

// buildUserPrompt собирает пользовательское сообщение для LLM.
// Разделы title/description включаются только если заполнены.
func buildUserPrompt(title string, description *string, transcript string) string {
	var sb strings.Builder

	if title != "" {
		sb.WriteString("Заголовок встречи: ")
		sb.WriteString(title)
		sb.WriteString("\n")
	}

	if description != nil && *description != "" {
		sb.WriteString("Описание встречи: ")
		sb.WriteString(*description)
		sb.WriteString("\n")
	}

	sb.WriteString("\nТранскрипция встречи:\n")
	sb.WriteString(transcript)

	return sb.String()
}

func decodeChatResponse(body io.Reader) (string, error) {
	var decoded ollamaChatResponse
	if err := json.NewDecoder(io.LimitReader(body, maxSummarySize)).Decode(&decoded); err != nil {
		return "", fmt.Errorf("decode ollama response: %w", err)
	}

	content := strings.TrimSpace(decoded.Message.Content)
	if content == "" {
		return "", errors.New("empty ollama response")
	}
	return content, nil
}
