package processor

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/logger"
	"github.com/SlawaBE/go-final-diploma/internal/model"
)

const (
	defaultQueueSize = 16
	finalizeTimeout  = 15 * time.Second
)

// repoCall выполняет запись в репозиторий с собственным дедлайном,
// не связанным с отменой контекста обработки. Встреча с незаписанным
// результатом остаётся активной в БД и подберётся Recover или при ручном retry.
func (p *Processor) repoCall(ctx context.Context, op func(context.Context) error, meetingID uint64, description string) error {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), finalizeTimeout)
	defer cancel()

	if err := op(writeCtx); err != nil {
		logger.Log.Error(
			"error "+description,
			"meetingID", meetingID,
			logger.Err(err),
		)
		return err
	}
	return nil
}

// Stage — стадия обработки встречи, точка входа в конвейер.
type Stage string

const (
	StageTranscribe Stage = "transcribe"
	StageSummarize  Stage = "summarize"
	StageFinalize   Stage = "finalize"
)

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
	inFlight sync.Map
	// startOnce одноразово запускает пулы воркеров,
	// stopOnce одноразово закрывает done.
	startOnce sync.Once
	stopOnce  sync.Once
	// done закрывается при остановке обработки: новые задачи не принимаются,
	// воркеры завершают текущую задачу и выходят. Очереди при этом не
	// закрываются — отправитель выходит по done, паники send-on-closed нет.
	done            chan struct{}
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
		done:           make(chan struct{}),
	}
}

var ErrStopped = errors.New("processing stopped")

func (p *Processor) stopped() bool {
	select {
	case <-p.done:
		return true
	default:
		return false
	}
}

// sendTo ставит встречу в очередь указанной стадии. Если задача не попала
// в очередь (обработка остановлена или ctx завершён), встреча снимается
// с учёта в конвейере.
func (p *Processor) sendTo(ctx context.Context, meetingID uint64, queue chan uint64) error {
	select {
	case queue <- meetingID:
		return nil
	case <-p.done:
		p.inFlight.Delete(meetingID)
		return ErrStopped
	case <-ctx.Done():
		p.inFlight.Delete(meetingID)
		return ctx.Err()
	}
}

// Enqueue ставит встречу в начало конвейера обработки:
// транскрибация -> суммаризация -> финализация.
// Блокируется до появления места в очереди либо до завершения ctx.
// Повторная постановка уже обрабатываемой встречи пропускается.
// Если обработка остановлена, возвращает ErrStopped.
func (p *Processor) Enqueue(ctx context.Context, meetingID uint64) error {
	return p.enqueueFrom(ctx, meetingID, p.transcribeCh)
}

// ProcessFrom ставит встречу в очередь указанной стадии конвейера
// (StageTranscribe, StageSummarize или StageFinalize).
// Неизвестная стадия — ошибка вызывающего, встреча в конвейер не попадает.
func (p *Processor) ProcessFrom(ctx context.Context, meetingID uint64, stage Stage) error {
	queue, err := p.queueOf(stage)
	if err != nil {
		return err
	}

	return p.enqueueFrom(ctx, meetingID, queue)
}

func (p *Processor) queueOf(stage Stage) (chan uint64, error) {
	switch stage {
	case StageTranscribe:
		return p.transcribeCh, nil
	case StageSummarize:
		return p.summarizeCh, nil
	case StageFinalize:
		return p.finalizeCh, nil
	default:
		return nil, fmt.Errorf("unknown stage: %q", stage)
	}
}

func (p *Processor) enqueueFrom(ctx context.Context, meetingID uint64, queue chan uint64) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if p.stopped() {
		return ErrStopped
	}

	if _, loaded := p.inFlight.LoadOrStore(meetingID, struct{}{}); loaded {
		return nil
	}

	return p.sendTo(ctx, meetingID, queue)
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

		err := p.sendTo(ctx, meeting.ID, p.recoverQueue(meeting))
		if err != nil {
			if errors.Is(err, ErrStopped) {
				return err
			}
			continue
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

// Start запускает пулы воркеров. При отмене ctx обработка останавливается:
// Enqueue/Recover перестают принимать задачи, воркеры завершают текущую
// задачу и выходят. Очереди при этом не закрываются: блокировка на них
// снята сигналом done, поэтому send-on-closed невозможен.
// Повторный вызов игнорируется.
func (p *Processor) Start(ctx context.Context) {
	p.startOnce.Do(func() {
		p.spawn(ctx, p.transcribeCh, p.transcribePool, p.transcribeWorker)
		p.spawn(ctx, p.summarizeCh, p.summarizePool, p.summarizeWorker)
		p.spawn(ctx, p.finalizeCh, 1, p.finalizeWorker)

		go func() {
			<-ctx.Done()
			p.Stop()
		}()
	})
}

// Stop останавливает обработку: новые задачи не принимаются, воркеры
// завершают текущую задачу и выходят. Повторный вызов игнорируется.
func (p *Processor) Stop() {
	p.stopOnce.Do(func() {
		close(p.done)
	})
}

// Wait ждёт завершения всех воркеров (после остановки обработки).
func (p *Processor) Wait() {
	p.workersWaitDone.Wait()
}

func (p *Processor) spawn(ctx context.Context, jobs <-chan uint64, pool int, handle func(context.Context, uint64)) {
	for range pool {
		p.workersWaitDone.Add(1)
		go func() {
			defer p.workersWaitDone.Done()

			for {
				select {
				case id := <-jobs:
					p.process(ctx, id, handle)
					if p.stopped() {
						return
					}
				case <-p.done:
					return
				}
			}
		}()
	}
}

// process выполняет задачу Meeting-обработчика. Паника — сбой сервиса,
// а не ошибка данных встречи: статус не меняется, встреча остаётся
// доступной для Recover при следующем старте.
func (p *Processor) process(ctx context.Context, meetingID uint64, handle func(context.Context, uint64)) {
	defer func() {
		if r := recover(); r != nil {
			logger.Log.Error("panic in processing worker",
				"meetingID", meetingID,
				"panic", r,
			)
			p.discard(ctx, meetingID, fmt.Errorf("panic: %v", r))
		}
	}()

	handle(ctx, meetingID)
}

// handleError решает судьбу задачи по характеру ошибки:
//   - таймаут, сетевая ошибка или отмена контекста (в т.ч. остановка
//     сервиса) — статус не трогаем, встречу подберёт Recover;
//   - всё остальное — реальная ошибка обработки, встреча переводится в failed.
func (p *Processor) handleError(ctx context.Context, meetingID uint64, cause error) {
	if isTransient(cause) || ctx.Err() != nil {
		p.discard(ctx, meetingID, cause)
		return
	}

	p.fail(ctx, meetingID, cause)
}

// discard освобождает встречу в конвейере, не меняя её статус:
// ошибка временная либо обработка прервана остановкой сервиса.
func (p *Processor) discard(ctx context.Context, meetingID uint64, cause error) {
	p.inFlight.Delete(meetingID)

	if ctx.Err() != nil {
		logger.Log.Info("meeting left for recover: processing stopped",
			"meetingID", meetingID,
			logger.Err(cause),
		)
		return
	}

	logger.Log.Warn("meeting processing interrupted, left for recover",
		"meetingID", meetingID,
		logger.Err(cause),
	)
}

// isTransient сообщает, является ли ошибка временной: таймаут запроса,
// сетевой сбой или отмена контекста. Такие ошибки не означают, что
// встреча не может быть обработана.
func isTransient(err error) bool {
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}

	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}

	return false
}

func (p *Processor) transcribeWorker(ctx context.Context, meetingID uint64) {
	started := time.Now()
	logger.Log.Info("worker started processing meeting", "stage", StageTranscribe, "meetingID", meetingID)

	if err := p.repoCall(ctx, func(c context.Context) error {
		return p.repo.UpdateStatus(c, meetingID, model.MeetingStatusProcessing, nil)
	}, meetingID, "update status to processing"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("update status to processing: %w", err))
		return
	}

	text, err := p.transcriber.Transcribe(ctx, meetingID)
	if err != nil {
		p.handleError(ctx, meetingID, fmt.Errorf("transcribe meeting: %w", err))
		return
	}

	if err = p.repoCall(ctx, func(c context.Context) error {
		return p.repo.SaveTranscript(c, meetingID, text)
	}, meetingID, "save transcript"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("save transcript: %w", err))
		return
	}

	if err = p.repoCall(ctx, func(c context.Context) error {
		return p.repo.UpdateStatus(c, meetingID, model.MeetingStatusTranscribed, nil)
	}, meetingID, "update status to transcribed"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("update status to transcribed: %w", err))
		return
	}

	logger.Log.Info("worker finished processing meeting",
		"stage", StageTranscribe,
		"meetingID", meetingID,
		"duration", time.Since(started),
	)

	select {
	case p.summarizeCh <- meetingID:
	case <-p.done:
		logger.Log.Debug("meeting left for recover: processing stopped", "meetingID", meetingID)
	case <-ctx.Done():
	}
}

func (p *Processor) summarizeWorker(ctx context.Context, meetingID uint64) {
	started := time.Now()
	logger.Log.Info("worker started processing meeting", "stage", StageSummarize, "meetingID", meetingID)

	if err := p.repoCall(ctx, func(c context.Context) error {
		return p.repo.UpdateStatus(c, meetingID, model.MeetingStatusProcessing, nil)
	}, meetingID, "update status to processing"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("update status to processing: %w", err))
		return
	}

	text, err := p.summarizer.Summarize(ctx, meetingID)
	if err != nil {
		p.handleError(ctx, meetingID, fmt.Errorf("summarize meeting: %w", err))
		return
	}

	if err = p.repoCall(ctx, func(c context.Context) error {
		return p.repo.SaveSummary(c, meetingID, text)
	}, meetingID, "save summary"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("save summary: %w", err))
		return
	}

	if err = p.repoCall(ctx, func(c context.Context) error {
		return p.repo.UpdateStatus(c, meetingID, model.MeetingStatusSummarized, nil)
	}, meetingID, "update status to summarized"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("update status to summarized: %w", err))
		return
	}

	logger.Log.Info("worker finished processing meeting",
		"stage", StageSummarize,
		"meetingID", meetingID,
		"duration", time.Since(started),
	)

	select {
	case p.finalizeCh <- meetingID:
	case <-p.done:
		logger.Log.Debug("meeting left for recover: processing stopped", "meetingID", meetingID)
	case <-ctx.Done():
	}
}

func (p *Processor) finalizeWorker(ctx context.Context, meetingID uint64) {
	started := time.Now()
	logger.Log.Info("worker started processing meeting", "stage", StageFinalize, "meetingID", meetingID)

	var transcript *model.MeetingTranscriptEntity
	if err := p.repoCall(ctx, func(c context.Context) error {
		var err error
		transcript, err = p.repo.GetTranscriptByMeeting(c, meetingID)
		return err
	}, meetingID, "get transcript for finalize"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("get transcript for finalize: %w", err))
		return
	}
	if transcript == nil || transcript.FullText == "" {
		p.discard(ctx, meetingID, errors.New("transcript is missing for finalize"))
		return
	}

	var summary *model.MeetingSummaryEntity
	if err := p.repoCall(ctx, func(c context.Context) error {
		var err error
		summary, err = p.repo.GetSummaryByMeeting(c, meetingID)
		return err
	}, meetingID, "get summary for finalize"); err != nil {
		p.discard(ctx, meetingID, fmt.Errorf("get summary for finalize: %w", err))
		return
	}
	if summary == nil || summary.Summary == "" {
		p.discard(ctx, meetingID, errors.New("summary is missing for finalize"))
		return
	}

	if err := p.repoCall(ctx, func(c context.Context) error {
		return p.repo.UpdateStatus(c, meetingID, model.MeetingStatusCompleted, nil)
	}, meetingID, "update status to completed"); err != nil {
		return
	}

	p.inFlight.Delete(meetingID)

	logger.Log.Info("worker finished processing meeting",
		"stage", StageFinalize,
		"meetingID", meetingID,
		"duration", time.Since(started),
	)
}

func (p *Processor) fail(ctx context.Context, meetingID uint64, cause error) {
	p.inFlight.Delete(meetingID)

	message := cause.Error()
	logger.Log.Error("meeting processing failed", "meetingID", meetingID, logger.Err(cause))

	if err := p.repoCall(ctx, func(c context.Context) error {
		return p.repo.UpdateStatus(c, meetingID, model.MeetingStatusFailed, &message)
	}, meetingID, "update status to failed"); err != nil {
		logger.Log.Error("failed to persist failed status; meeting left for recover",
			"meetingID", meetingID,
			logger.Err(err),
		)
	}
}
