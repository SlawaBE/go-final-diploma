package processor

import (
	"context"
	"errors"
	"sync"
	"testing"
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

	repo.waitTerminal(t)
	cancel()
	p.Wait()

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusTranscribed,
		model.MeetingStatusProcessing,
		model.MeetingStatusSummarized,
		model.MeetingStatusFailed,
	}, repo.statusCalls(meetingID))
	assert.Contains(t, repo.lastErrorMessage(), "get transcript for finalize")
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

	assert.Equal(t, []model.MeetingStatus{
		model.MeetingStatusProcessing,
		model.MeetingStatusFailed,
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
