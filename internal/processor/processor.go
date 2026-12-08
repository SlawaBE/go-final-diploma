package processor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
	"github.com/SlawaBE/go-final-diploma/internal/model"
)

const defaultQueueSize = 16

type Processor struct {
	repo           MeetingRepository
	transcriber    Transcriber
	summarizer     Summarizer
	transcribeCh   chan uint64
	summarizeCh    chan uint64
	finalizeCh     chan uint64
	transcribePool int
	summarizePool  int
	// inFlight — встречи, находящиеся сейчас в конвейере. Защита от двойной
	// постановки при гонке Enqueue (из handler) и Recover (при старте)
	inFlight        sync.Map
	stopOnce        sync.Once
	workersWaitDone sync.WaitGroup
}

func NewProcessor(
	repo MeetingRepository,
	transcriber Transcriber,
	summarizer Summarizer,
	workersCount, queueSize int,
) *Processor {
	if workersCount <= 0 {
		workersCount = 1
	}
	if queueSize <= 0 {
		queueSize = defaultQueueSize
	}

	return &Processor{
		repo:           repo,
		transcriber:    transcriber,
		summarizer:     summarizer,
		transcribeCh:   make(chan uint64, queueSize),
		summarizeCh:    make(chan uint64, queueSize),
		finalizeCh:     make(chan uint64, queueSize),
		transcribePool: workersCount,
		summarizePool:  workersCount,
	}
}

// Enqueue ставит встречу в начало конвейера обработки:
// транскрибация -> суммаризация -> финализация.
// Блокируется до появления места в очереди либо до завершения ctx.
// Повторная постановка уже обрабатываемой встречи пропускается.
func (p *Processor) Enqueue(ctx context.Context, meetingID uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if _, loaded := p.inFlight.LoadOrStore(meetingID, struct{}{}); loaded {
		return nil
	}

	select {
	case p.transcribeCh <- meetingID:
		return nil
	case <-ctx.Done():
		p.inFlight.Delete(meetingID)
		return ctx.Err()
	}
}

// Recover выгружает незавершённые встречи из БД и раскладывает их
// по очередям с учётом уже сохранённых артефактов. Статусы не меняет.
func (p *Processor) Recover(ctx context.Context) error {
	meetings, err := p.repo.ListActiveMeetings(ctx)
	if err != nil {
		return fmt.Errorf("list active meetings: %w", err)
	}

	for _, meeting := range meetings {
		if _, loaded := p.inFlight.LoadOrStore(meeting.ID, struct{}{}); loaded {
			// Встреча уже в конвейере: её поставил Enqueue до Recover.
			continue
		}

		select {
		case p.recoverQueue(meeting) <- meeting.ID:
		case <-ctx.Done():
			p.inFlight.Delete(meeting.ID)
			return ctx.Err()
		}

		logger.Log.Info("meeting restored for processing",
			"meetingID", meeting.ID,
			"status", meeting.Status,
		)
	}

	logger.Log.Info("unfinished meetings restored", "count", len(meetings))
	return nil
}

// recoverQueue выбирает очередь конвейера по наличию артефактов:
// статус может отставать от реально сохранённых результатов при краше.
func (p *Processor) recoverQueue(meeting model.ActiveMeeting) chan uint64 {
	switch {
	case meeting.HasSummary:
		return p.finalizeCh
	case meeting.HasTranscript:
		return p.summarizeCh
	default:
		return p.transcribeCh
	}
}

// Start запускает пулы воркеров. При отмене ctx новые задачи не принимаются,
// воркеры дообрабатывают очередь и завершаются. Повторный вызов игнорируется.
func (p *Processor) Start(ctx context.Context) {
	p.stopOnce.Do(func() {
		p.spawn(ctx, p.transcribeCh, p.transcribePool, p.transcribeWorker)
		p.spawn(ctx, p.summarizeCh, p.summarizePool, p.summarizeWorker)
		p.spawn(ctx, p.finalizeCh, 1, p.finalizeWorker)

		go func() {
			<-ctx.Done()
			defer func() {
				if r := recover(); r != nil {
					logger.Log.Warn("processing channels closed with pending send", "panic", r)
				}
			}()

			close(p.transcribeCh)
			close(p.summarizeCh)
			close(p.finalizeCh)
		}()
	})
}

// Wait ждёт завершения всех воркеров (после закрытия каналов).
func (p *Processor) Wait() {
	p.workersWaitDone.Wait()
}

func (p *Processor) spawn(ctx context.Context, jobs <-chan uint64, pool int, handle func(context.Context, uint64)) {
	for range pool {
		p.workersWaitDone.Add(1)
		go func() {
			defer p.workersWaitDone.Done()

			for id := range jobs {
				p.process(ctx, id, handle)
			}
		}()
	}
}

func (p *Processor) process(ctx context.Context, meetingID uint64, handle func(context.Context, uint64)) {
	defer func() {
		if r := recover(); r != nil {
			p.fail(ctx, meetingID, fmt.Errorf("panic: %v", r))
		}
	}()

	handle(ctx, meetingID)
}

func (p *Processor) transcribeWorker(ctx context.Context, meetingID uint64) {
	started := time.Now()
	logger.Log.Info("worker started processing meeting", "stage", "transcribe", "meetingID", meetingID)

	if err := p.repo.UpdateStatus(ctx, meetingID, model.MeetingStatusProcessing, nil); err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("update status to processing: %w", err))
		return
	}

	text, err := p.transcriber.Transcribe(ctx, meetingID)
	if err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("transcribe meeting: %w", err))
		return
	}

	if err = p.repo.SaveTranscript(ctx, meetingID, text); err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("save transcript: %w", err))
		return
	}

	if err = p.repo.UpdateStatus(ctx, meetingID, model.MeetingStatusTranscribed, nil); err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("update status to transcribed: %w", err))
		return
	}

	logger.Log.Info("worker finished processing meeting",
		"stage", "transcribe",
		"meetingID", meetingID,
		"duration", time.Since(started),
	)

	select {
	case p.summarizeCh <- meetingID:
	case <-ctx.Done():
	}
}

func (p *Processor) summarizeWorker(ctx context.Context, meetingID uint64) {
	started := time.Now()
	logger.Log.Info("worker started processing meeting", "stage", "summarize", "meetingID", meetingID)

	if err := p.repo.UpdateStatus(ctx, meetingID, model.MeetingStatusProcessing, nil); err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("update status to processing: %w", err))
		return
	}

	text, err := p.summarizer.Summarize(ctx, meetingID)
	if err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("summarize meeting: %w", err))
		return
	}

	if err = p.repo.SaveSummary(ctx, meetingID, text); err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("save summary: %w", err))
		return
	}

	if err = p.repo.UpdateStatus(ctx, meetingID, model.MeetingStatusSummarized, nil); err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("update status to summarized: %w", err))
		return
	}

	logger.Log.Info("worker finished processing meeting",
		"stage", "summarize",
		"meetingID", meetingID,
		"duration", time.Since(started),
	)

	select {
	case p.finalizeCh <- meetingID:
	case <-ctx.Done():
	}
}

func (p *Processor) finalizeWorker(ctx context.Context, meetingID uint64) {
	started := time.Now()
	logger.Log.Info("worker started processing meeting", "stage", "finalize", "meetingID", meetingID)

	transcript, err := p.repo.GetTranscriptByMeeting(ctx, meetingID)
	if err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("get transcript for finalize: %w", err))
		return
	}
	if transcript == nil || transcript.FullText == "" {
		p.fail(ctx, meetingID, errors.New("transcript is missing for finalize"))
		return
	}

	summary, err := p.repo.GetSummaryByMeeting(ctx, meetingID)
	if err != nil {
		p.fail(ctx, meetingID, fmt.Errorf("get summary for finalize: %w", err))
		return
	}
	if summary == nil || summary.Summary == "" {
		p.fail(ctx, meetingID, errors.New("summary is missing for finalize"))
		return
	}

	if err = p.repo.UpdateStatus(ctx, meetingID, model.MeetingStatusCompleted, nil); err != nil {
		logger.Log.Error(
			"error update status to completed",
			"meetingID", meetingID,
			logger.Err(err),
		)
		return
	}

	p.inFlight.Delete(meetingID)

	logger.Log.Info("worker finished processing meeting",
		"stage", "finalize",
		"meetingID", meetingID,
		"duration", time.Since(started),
	)
}

func (p *Processor) fail(ctx context.Context, meetingID uint64, cause error) {
	p.inFlight.Delete(meetingID)

	message := cause.Error()
	logger.Log.Error("meeting processing failed", "meetingID", meetingID, logger.Err(cause))

	if err := p.repo.UpdateStatus(context.WithoutCancel(ctx), meetingID, model.MeetingStatusFailed, &message); err != nil {
		logger.Log.Error(
			"error update status to failed",
			"meetingID", meetingID,
			logger.Err(err),
		)
	}
}
