package processor

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordedCall struct {
	op           string
	meetingID    uint64
	status       model.MeetingStatus
	errorMessage string
}

type MockMeetingRepository struct {
	mu sync.Mutex

	updateStatusErr   error
	transcribeErr     error
	summarizeErr      error
	transcript        *model.MeetingTranscriptEntity
	summary           *model.MeetingSummaryEntity
	activeMeetings    []model.ActiveMeeting
	listActiveMeetErr error

	calls []recordedCall
	done  chan struct{}
}

func NewMockMeetingRepository() *MockMeetingRepository {
	return &MockMeetingRepository{done: make(chan struct{})}
}

func (m *MockMeetingRepository) UpdateStatus(ctx context.Context, id uint64, status model.MeetingStatus, errorMessage *string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.updateStatusErr != nil {
		return m.updateStatusErr
	}

	call := recordedCall{op: "UpdateStatus", meetingID: id, status: status}
	if errorMessage != nil {
		call.errorMessage = *errorMessage
	}
	m.calls = append(m.calls, call)

	if status == model.MeetingStatusCompleted || status == model.MeetingStatusFailed {
		select {
		case <-m.done:
		default:
			close(m.done)
		}
	}

	return nil
}

func (m *MockMeetingRepository) SaveTranscript(ctx context.Context, meetingID uint64, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.transcribeErr != nil {
		return m.transcribeErr
	}
	m.calls = append(m.calls, recordedCall{op: "SaveTranscript", meetingID: meetingID})
	return nil
}

func (m *MockMeetingRepository) SaveSummary(ctx context.Context, meetingID uint64, text string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.summarizeErr != nil {
		return m.summarizeErr
	}
	m.calls = append(m.calls, recordedCall{op: "SaveSummary", meetingID: meetingID})
	return nil
}

func (m *MockMeetingRepository) GetTranscriptByMeeting(ctx context.Context, meetingID uint64) (*model.MeetingTranscriptEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.transcript == nil {
		return nil, errors.New("not found")
	}
	return m.transcript, nil
}

func (m *MockMeetingRepository) GetSummaryByMeeting(ctx context.Context, meetingID uint64) (*model.MeetingSummaryEntity, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.summary == nil {
		return nil, errors.New("not found")
	}
	return m.summary, nil
}

func (m *MockMeetingRepository) ListActiveMeetings(ctx context.Context) ([]model.ActiveMeeting, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.listActiveMeetErr != nil {
		return nil, m.listActiveMeetErr
	}
	return m.activeMeetings, nil
}

func (m *MockMeetingRepository) statusCalls(id uint64) []model.MeetingStatus {
	m.mu.Lock()
	defer m.mu.Unlock()

	var statuses []model.MeetingStatus
	for _, c := range m.calls {
		if c.op == "UpdateStatus" && c.meetingID == id {
			statuses = append(statuses, c.status)
		}
	}
	return statuses
}

func (m *MockMeetingRepository) lastErrorMessage() string {
	m.mu.Lock()
	defer m.mu.Unlock()

	for i := len(m.calls) - 1; i >= 0; i-- {
		if m.calls[i].op == "UpdateStatus" && m.calls[i].status == model.MeetingStatusFailed {
			return m.calls[i].errorMessage
		}
	}
	return ""
}

func (m *MockMeetingRepository) waitTerminal(t *testing.T) {
	t.Helper()

	select {
	case <-m.done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for terminal status")
	}
}

type stubTranscriber struct {
	err     error
	callsCh chan uint64
}

func (s *stubTranscriber) Transcribe(ctx context.Context, meetingID uint64) (string, error) {
	if s.callsCh != nil {
		s.callsCh <- meetingID
	}
	if s.err != nil {
		return "", s.err
	}
	return "Транскрипция встречи", nil
}

type stubSummarizer struct {
	err     error
	callsCh chan uint64
}

func (s *stubSummarizer) Summarize(ctx context.Context, meetingID uint64) (string, error) {
	if s.callsCh != nil {
		s.callsCh <- meetingID
	}
	if s.err != nil {
		return "", s.err
	}
	return "Краткая выжимка", nil
}

func newTestProcessor(t *testing.T, repo MeetingRepository, tr Transcriber, sm Summarizer) *Processor {
	t.Helper()

	return NewProcessor(repo, tr, sm, 2, 16)
}

func TestProcessorFullPipeline(t *testing.T) {
	const meetingID = uint64(42)

	repo := NewMockMeetingRepository()
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "Транскрипция встречи"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "Краткая выжимка"}

	transcribeStarted := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &stubTranscriber{callsCh: transcribeStarted}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Enqueue(context.Background(), meetingID))

	require.Equal(t, meetingID, <-transcribeStarted)

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	// processing ставится воркером на каждом этапе.
	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
		model.MeetingStatusCompleted,
	}, repo.statusCalls(meetingID))
}

func TestProcessorTranscribeError(t *testing.T) {
	const meetingID = uint64(7)

	repo := NewMockMeetingRepository()

	transcribeStarted := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &stubTranscriber{err: errors.New("asr down"), callsCh: transcribeStarted}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Enqueue(context.Background(), meetingID))
	require.Equal(t, meetingID, <-transcribeStarted)

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusFailed,
	}, repo.statusCalls(meetingID))
	assert.Contains(t, repo.lastErrorMessage(), "asr down")
}

func TestProcessorSummarizeError(t *testing.T) {
	const meetingID = uint64(8)

	repo := NewMockMeetingRepository()

	transcribeStarted := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &stubTranscriber{callsCh: transcribeStarted}, &stubSummarizer{err: errors.New("llm timeout")})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Enqueue(context.Background(), meetingID))
	require.Equal(t, meetingID, <-transcribeStarted)

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusFailed,
	}, repo.statusCalls(meetingID))
	assert.Contains(t, repo.lastErrorMessage(), "llm timeout")
}

func TestProcessorFinalizeMissingTranscript(t *testing.T) {
	const meetingID = uint64(9)

	repo := NewMockMeetingRepository()

	transcribeStarted := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &stubTranscriber{callsCh: transcribeStarted}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Enqueue(context.Background(), meetingID))
	require.Equal(t, meetingID, <-transcribeStarted)

	// Терминального статуса нет: ждём, пока стадия дойдёт до summarized
	// и finalize abandonит встречу.
	assert.Eventually(t, func() bool {
		for _, s := range repo.statusCalls(meetingID) {
			if s == model.MeetingStatusSummarized {
				return true
			}
		}
		return false
	}, 3*time.Second, 10*time.Millisecond)

	cancel()
	p.Wait()

	// Missing transcript — ошибка данных, а не сервиса: статус не трогаем,
	// встреча остаётся доступной для Recover.
	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
	}, repo.statusCalls(meetingID))
}

func TestProcessorPanicInWorkerDoesNotKillPool(t *testing.T) {
	const (
		badMeetingID  = uint64(1)
		goodMeetingID = uint64(2)
	)

	repo := NewMockMeetingRepository()
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: goodMeetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: goodMeetingID, Summary: "summary"}

	transcribeStarted := make(chan uint64, 8)
	p := newTestProcessor(t, repo, &panicingStubTranscriber{panicOn: badMeetingID, callsCh: transcribeStarted}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Enqueue(context.Background(), goodMeetingID))
	<-transcribeStarted

	repo.waitTerminal(t)

	// Пул выжил после паники: следующая задача обрабатывается.
	require.NoError(t, p.Enqueue(context.Background(), badMeetingID))
	<-transcribeStarted

	cancel()
	p.Wait()

	// Паника — сбой сервиса: статус встречи не меняется,
	// она остаётся в processing и подберётся Recover.
	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
	}, repo.statusCalls(badMeetingID))
	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
		model.MeetingStatusCompleted,
	}, repo.statusCalls(goodMeetingID))
}

type panicingStubTranscriber struct {
	panicOn uint64
	callsCh chan uint64
}

func (p *panicingStubTranscriber) Transcribe(ctx context.Context, id uint64) (string, error) {
	if p.callsCh != nil {
		p.callsCh <- id
	}
	if id == p.panicOn {
		panic("boom")
	}
	return "Транскрипция встречи", nil
}

func TestNewProcessorQueueSize(t *testing.T) {
	repo := NewMockMeetingRepository()

	tests := []struct {
		name          string
		queueSize     int
		expectedQueue int
	}{
		{"custom size", 4, 4},
		{"zero falls back to default", 0, defaultQueueSize},
		{"negative falls back to default", -1, defaultQueueSize},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := NewProcessor(repo, &stubTranscriber{}, &stubSummarizer{}, 1, tc.queueSize)

			if got := cap(p.transcribeCh); got != tc.expectedQueue {
				t.Errorf("ожидался размер очереди %d, получен %d", tc.expectedQueue, got)
			}
			if got := cap(p.summarizeCh); got != tc.expectedQueue {
				t.Errorf("ожидался размер очереди %d, получен %d", tc.expectedQueue, got)
			}
			if got := cap(p.finalizeCh); got != tc.expectedQueue {
				t.Errorf("ожидался размер очереди %d, получен %d", tc.expectedQueue, got)
			}
		})
	}
}

func TestProcessorEnqueueRespectsContextCancel(t *testing.T) {
	repo := NewMockMeetingRepository()

	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	err := p.Enqueue(ctx, 1)
	assert.ErrorIs(t, err, context.Canceled)

	p.Wait()
}

// ---------- Recover ----------

func TestRecoverQueueSelection(t *testing.T) {
	repo := NewMockMeetingRepository()
	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	tests := []struct {
		name     string
		meeting  model.ActiveMeeting
		expected chan uint64
	}{
		{
			name:     "no artifacts goes to transcribe",
			meeting:  model.ActiveMeeting{Status: model.MeetingStatusProcessing},
			expected: p.transcribeCh,
		},
		{
			name:     "transcript only goes to summarize",
			meeting:  model.ActiveMeeting{Status: model.MeetingStatusProcessing, HasTranscript: true},
			expected: p.summarizeCh,
		},
		{
			name:     "summary present goes to finalize",
			meeting:  model.ActiveMeeting{Status: model.MeetingStatusSummarized, HasTranscript: true, HasSummary: true},
			expected: p.finalizeCh,
		},
		{
			name:     "stale summary wins over status",
			meeting:  model.ActiveMeeting{Status: model.MeetingStatusProcessing, HasTranscript: true, HasSummary: true},
			expected: p.finalizeCh,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.expected, p.recoverQueue(tc.meeting))
		})
	}
}

func TestProcessorRecoverFromTranscribeStage(t *testing.T) {
	const meetingID = uint64(51)

	repo := NewMockMeetingRepository()
	repo.activeMeetings = []model.ActiveMeeting{
		{ID: meetingID, Status: model.MeetingStatusProcessing},
	}
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Recover(ctx))

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
		model.MeetingStatusCompleted,
	}, repo.statusCalls(meetingID))
}

func TestProcessorRecoverFromSummarizeStage(t *testing.T) {
	const meetingID = uint64(52)

	repo := NewMockMeetingRepository()
	repo.activeMeetings = []model.ActiveMeeting{
		{ID: meetingID, Status: model.MeetingStatusTranscribed, HasTranscript: true},
	}
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Recover(ctx))

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	// Транскрибация не запускается — суммаризация стартует сразу.
	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
		model.MeetingStatusCompleted,
	}, repo.statusCalls(meetingID))
}

func TestProcessorRecoverFromFinalizeStage(t *testing.T) {
	const meetingID = uint64(53)

	repo := NewMockMeetingRepository()
	repo.activeMeetings = []model.ActiveMeeting{
		{ID: meetingID, Status: model.MeetingStatusSummarized, HasTranscript: true, HasSummary: true},
	}
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Recover(ctx))

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	// Все стадии пройдены: финализация сразу закрывает встречу.
	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusCompleted,
	}, repo.statusCalls(meetingID))
}

// blockingTranscriber удерживает задачу в обработке до закрытия gate,
// чтобы вторая постановка гарантированно застала встречу в конвейере.
type blockingTranscriber struct {
	gate    chan struct{}
	callsCh chan uint64
}

func (b *blockingTranscriber) Transcribe(ctx context.Context, meetingID uint64) (string, error) {
	if b.callsCh != nil {
		b.callsCh <- meetingID
	}
	<-b.gate
	return "Транскрипция встречи", nil
}

func TestProcessorEnqueueDeduplicatesInFlightMeeting(t *testing.T) {
	const meetingID = uint64(61)

	repo := NewMockMeetingRepository()
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

	gate := make(chan struct{})
	started := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &blockingTranscriber{gate: gate, callsCh: started}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.Enqueue(ctx, meetingID))
	require.Equal(t, meetingID, <-started, "воркер взял задачу и блокируется")

	// Повторная постановка той же встречи — no-op.
	require.NoError(t, p.Enqueue(ctx, meetingID))

	close(gate)
	repo.waitTerminal(t)
	cancel()
	p.Wait()

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
		model.MeetingStatusCompleted,
	}, repo.statusCalls(meetingID))
}

func TestProcessorRecoverSkipsInFlightMeeting(t *testing.T) {
	const meetingID = uint64(62)

	repo := NewMockMeetingRepository()
	repo.activeMeetings = []model.ActiveMeeting{
		{ID: meetingID, Status: model.MeetingStatusProcessing},
	}
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

	gate := make(chan struct{})
	started := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &blockingTranscriber{gate: gate, callsCh: started}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	// Встреча уже в конвейере через Enqueue; Recover видит её в БД
	// (статус processing без артефактов) и обязан пропустить.
	require.NoError(t, p.Enqueue(ctx, meetingID))
	require.Equal(t, meetingID, <-started)

	require.NoError(t, p.Recover(ctx))

	close(gate)
	repo.waitTerminal(t)
	cancel()
	p.Wait()

	// Ровно одна цепочка: Recover не устроил вторую обработку.
	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
		model.MeetingStatusCompleted,
	}, repo.statusCalls(meetingID))
}

func TestProcessorAllowsReenqueueAfterCompletion(t *testing.T) {
	const meetingID = uint64(64)

	repo := NewMockMeetingRepository()
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	// Первая обработка доходит до конца, id освобождается из inFlight.
	require.NoError(t, p.Enqueue(ctx, meetingID))
	repo.waitTerminal(t)

	// Повторная постановка проходит.
	require.NoError(t, p.Enqueue(ctx, meetingID))

	// Ждём вторую терминальную запись.
	assert.Eventually(t, func() bool {
		var completed int
		for _, s := range repo.statusCalls(meetingID) {
			if s == model.MeetingStatusCompleted {
				completed++
			}
		}
		return completed == 2
	}, 3*time.Second, 10*time.Millisecond)

	cancel()
	p.Wait()
}

func TestProcessorRecoverListError(t *testing.T) {
	repo := NewMockMeetingRepository()
	repo.listActiveMeetErr = errors.New("db down")

	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	err := p.Recover(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "db down")

	p.Wait()
}

type networkError struct{ msg string }

func (e *networkError) Error() string   { return e.msg }
func (e *networkError) Timeout() bool   { return false }
func (e *networkError) Temporary() bool { return true }

// TestProcessorTransientErrorDoesNotFailTransient ошибки (таймаут запроса,
// сетевой сбой) не означают, что встреча не может быть обработана:
// статус не меняется, встречу подберёт Recover.
func TestProcessorTransientErrorDoesNotFail(t *testing.T) {
	tests := []struct {
		name string
		err  error
	}{
		{"deadline exceeded", fmt.Errorf("chat: %w", context.DeadlineExceeded)},
		{"context canceled", fmt.Errorf("chat: %w", context.Canceled)},
		{"network error", &networkError{msg: "connection refused"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			const meetingID = uint64(11)

			repo := NewMockMeetingRepository()
			transcribeStarted := make(chan uint64, 1)
			p := newTestProcessor(t, repo, &stubTranscriber{err: tc.err, callsCh: transcribeStarted}, &stubSummarizer{})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			p.Start(ctx)

			require.NoError(t, p.Enqueue(context.Background(), meetingID))
			require.Equal(t, meetingID, <-transcribeStarted)

			// Терминального статуса нет — ждём завершения воркера.
			cancel()
			p.Wait()

			assert.Equal(t, []model.MeetingStatus{
				model.MeetingStatusProcessing,
			}, repo.statusCalls(meetingID))
		})
	}
}

// stopGateTranscriber сообщает о старте и ждёт открытия gate, чтобы тест
// гарантированно застал воркер внутри стадии на момент остановки.
type stopGateTranscriber struct {
	gate    chan struct{}
	started chan uint64
}

func (s *stopGateTranscriber) Transcribe(ctx context.Context, meetingID uint64) (string, error) {
	s.started <- meetingID
	select {
	case <-s.gate:
		return "Транскрипция встречи", nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// TestProcessorStopLeavesMeetingForRecover остановка сервиса не переводит
// встречу в failed: недоделанная задача бросается, статус остаётся,
// встречу подберёт Recover при следующем старте.
func TestProcessorStopLeavesMeetingForRecover(t *testing.T) {
	const meetingID = uint64(77)

	repo := NewMockMeetingRepository()
	gate := make(chan struct{})
	started := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &stopGateTranscriber{gate: gate, started: started}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)

	require.NoError(t, p.Enqueue(context.Background(), meetingID))
	require.Equal(t, meetingID, <-started, "воркер взял задачу и блокируется")

	cancel()
	close(gate)
	p.Wait()

	// Остановка не должна переводить встречу в failed: либо задача
	// брошена (статус processing), либо успела сохраниться (transcribed).
	statuses := repo.statusCalls(meetingID)
	assert.NotContains(t, statuses, model.MeetingStatusFailed)
	assert.Contains(t, statuses, model.MeetingStatusProcessing)

	// После остановки новые задачи не принимаются.
	assert.ErrorIs(t, p.Enqueue(context.Background(), meetingID+1), ErrStopped)
}

// TestProcessorEnqueueDuringShutdownDoesNotPanic гонка «Enqueue из
// HTTP-хендлера против остановки» не должна приводить к панике
// send-on-closed (прогонять под -race).
func TestProcessorEnqueueDuringShutdownDoesNotPanic(t *testing.T) {
	repo := NewMockMeetingRepository()

	p := newTestProcessor(t, repo, &stubTranscriber{}, &stubSummarizer{})

	ctx, cancel := context.WithCancel(context.Background())
	p.Start(ctx)

	const senders = 8
	var wg sync.WaitGroup
	for i := range senders {
		wg.Add(1)
		go func(id uint64) {
			defer wg.Done()
			// Ошибка допустима: Enqueue либо ставит задачу,
			// либо получает ErrStopped/ctx.Err() после остановки.
			_ = p.Enqueue(context.Background(), id)
		}(uint64(i))
	}

	cancel()
	wg.Wait()
	p.Wait()
}

// TestProcessorEnqueueFromSummarizeStage постановка со стадии summarize
// пропускает транскрибацию: статус processing ставит summarize-воркер.
// Транскрипта в репозитории нет — finalize не может завершить встречу
// и оставляет её для Recover, это штатное поведение.
func TestProcessorEnqueueFromSummarizeStage(t *testing.T) {
	const meetingID = uint64(90)

	repo := NewMockMeetingRepository()

	transcribeStarted := make(chan uint64, 1)
	summarizeStarted := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &stubTranscriber{callsCh: transcribeStarted}, &stubSummarizer{callsCh: summarizeStarted})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.ProcessFrom(ctx, meetingID, StageSummarize))
	require.Equal(t, meetingID, <-summarizeStarted)

	// Ждём, пока стадия дойдёт до summarized: терминального статуса нет,
	// встречу бросит finalize из-за отсутствующего транскрипта.
	assert.Eventually(t, func() bool {
		for _, s := range repo.statusCalls(meetingID) {
			if s == model.MeetingStatusSummarized {
				return true
			}
		}
		return false
	}, 3*time.Second, 10*time.Millisecond)

	cancel()
	p.Wait()

	select {
	case <-transcribeStarted:
		t.Fatal("transcribe worker should not be called")
	default:
	}

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
	}, repo.statusCalls(meetingID))
}

// TestProcessorProcessFromFinalizeStage постановка со стадии finalize
// не вызывает transcriber и summarizer, только завершает встречу.
func TestProcessorProcessFromFinalizeStage(t *testing.T) {
	const meetingID = uint64(91)

	repo := NewMockMeetingRepository()
	repo.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
	repo.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

	transcribeStarted := make(chan uint64, 1)
	summarizeStarted := make(chan uint64, 1)
	p := newTestProcessor(t, repo, &stubTranscriber{callsCh: transcribeStarted}, &stubSummarizer{callsCh: summarizeStarted})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.Start(ctx)

	require.NoError(t, p.ProcessFrom(ctx, meetingID, StageFinalize))

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	select {
	case <-transcribeStarted:
		t.Fatal("transcribe worker should not be called")
	default:
	}
	select {
	case <-summarizeStarted:
		t.Fatal("summarize worker should not be called")
	default:
	}

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusCompleted,
	}, repo.statusCalls(meetingID))
}

// TestProcessorProcessFromUnknownStage неизвестная стадия — ошибка вызывающего,
// встреча не ставится в конвейер.
func TestProcessorProcessFromUnknownStage(t *testing.T) {
	p := newTestProcessor(t, NewMockMeetingRepository(), &stubTranscriber{}, &stubSummarizer{})

	err := p.ProcessFrom(context.Background(), 1, Stage("translate"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unknown stage")

	_, loaded := p.inFlight.LoadOrStore(uint64(1), struct{}{})
	assert.False(t, loaded, "встреча не должна попадать в inFlight")
}

// ---------- Остановка и отмена (testing/synctest) ----------

// blockingRepoRepository заглушка MeetingRepository, которая блокируется
// до открытия gate внутри первой записи.
type blockingRepoRepository struct {
	*MockMeetingRepository
	gate    chan struct{}
	started chan struct{}
}

func (b *blockingRepoRepository) block() error {
	if b.started != nil {
		close(b.started)
	}
	<-b.gate
	return nil
}

func (b *blockingRepoRepository) UpdateStatus(ctx context.Context, id uint64, status model.MeetingStatus, errorMessage *string) error {
	if err := b.block(); err != nil {
		return err
	}
	return b.MockMeetingRepository.UpdateStatus(ctx, id, status, errorMessage)
}

func (b *blockingRepoRepository) SaveTranscript(ctx context.Context, meetingID uint64, text string) error {
	if err := b.block(); err != nil {
		return err
	}
	return b.MockMeetingRepository.SaveTranscript(ctx, meetingID, text)
}

// holdTranscriber удерживает задачу в стадии транскрибации до открытия
// gate: первая встреча Recover остаётся «в работе», очередь не разгружается.
type holdTranscriber struct {
	hold    chan struct{}
	holding chan struct{}
}

func (h *holdTranscriber) Transcribe(ctx context.Context, meetingID uint64) (string, error) {
	if h.holding != nil {
		close(h.holding)
	}
	<-h.hold
	return "Транскрипция встречи", nil
}

// TestProcessorSendToFullQueueUnblocksOnStop блокировка отправки в полную
// очередь снимается остановкой: Enqueue не зависает, встреча снимается
// с учёта в конвейере, Wait завершается.
func TestProcessorSendToFullQueueUnblocksOnStop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		repo := &blockingRepoRepository{
			MockMeetingRepository: NewMockMeetingRepository(),
			gate:                  make(chan struct{}),
		}

		p := NewProcessor(repo, &stubTranscriber{}, &stubSummarizer{}, 1, 1)
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		p.Start(ctx)
		synctest.Wait()

		require.NoError(t, p.Enqueue(context.Background(), 1))
		synctest.Wait()

		require.NoError(t, p.Enqueue(context.Background(), 2))
		synctest.Wait()
		require.Equal(t, 1, len(p.transcribeCh), "очередь должна быть полной")

		const thirdID = uint64(3)
		sendDone := make(chan error, 1)
		go func() {
			sendDone <- p.Enqueue(context.Background(), thirdID)
		}()
		synctest.Wait()

		select {
		case err := <-sendDone:
			t.Fatalf("отправка в полную очередь не должна завершиться до остановки: %v", err)
		default:
		}

		p.Stop()
		synctest.Wait()

		select {
		case err := <-sendDone:
			require.ErrorIs(t, err, ErrStopped)
		default:
			t.Fatal("отправка в полную очередь должна разблокироваться остановкой")
		}

		close(repo.gate)
		synctest.Wait()

		p.Wait()
		synctest.Wait()

		_, loaded := p.inFlight.Load(thirdID)
		assert.False(t, loaded, "встреча должна быть снята с учёта при ErrStopped")
	})
}

// TestRecoverMeetingSavedForNextRecover остановка во время Recover не
// теряет встречу: она остаётся в БД без терминального статуса и
// подхватывается следующим Recover.
func TestRecoverMeetingSavedForNextRecover(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const meetingID = uint64(101)

		blocking := &blockingRepoRepository{
			MockMeetingRepository: NewMockMeetingRepository(),
			gate:                  make(chan struct{}),
			started:               make(chan struct{}),
		}
		tr := &holdTranscriber{hold: make(chan struct{}), holding: make(chan struct{})}
		p := NewProcessor(blocking, tr, &stubSummarizer{}, 1, 1)

		firstCtx, cancelFirst := context.WithCancel(context.Background())
		defer cancelFirst()
		p.Start(firstCtx)
		synctest.Wait()

		blocking.activeMeetings = []model.ActiveMeeting{
			{ID: meetingID, Status: model.MeetingStatusProcessing},
			{ID: meetingID + 1, Status: model.MeetingStatusProcessing},
		}

		go p.Recover(firstCtx)
		synctest.Wait()

		p.Stop()
		synctest.Wait()

		close(tr.hold)
		close(blocking.gate)
		synctest.Wait()

		p.Wait()
		synctest.Wait()

		statuses := blocking.statusCalls(meetingID)
		assert.NotContains(t, statuses, model.MeetingStatusFailed)
		_, loaded := p.inFlight.Load(meetingID)
		assert.False(t, loaded)

		repo2 := NewMockMeetingRepository()
		repo2.activeMeetings = []model.ActiveMeeting{
			{ID: meetingID, Status: model.MeetingStatusProcessing},
		}
		repo2.transcript = &model.MeetingTranscriptEntity{MeetingID: meetingID, FullText: "text"}
		repo2.summary = &model.MeetingSummaryEntity{MeetingID: meetingID, Summary: "summary"}

		p2 := newTestProcessor(t, repo2, &stubTranscriber{}, &stubSummarizer{})
		secondCtx, cancelSecond := context.WithCancel(context.Background())
		defer cancelSecond()
		p2.Start(secondCtx)

		require.NoError(t, p2.Recover(secondCtx))
		repo2.waitTerminal(t)
		cancelSecond()
		p2.Wait()

		assert.Equal(t, []model.MeetingStatus{
			model.MeetingStatusProcessing,
			model.MeetingStatusTranscribed,
			model.MeetingStatusProcessing,
			model.MeetingStatusSummarized,
			model.MeetingStatusCompleted,
		}, repo2.statusCalls(meetingID))
	})
}
