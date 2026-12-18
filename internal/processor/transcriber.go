package processor

import (
	"context"
	"fmt"
)

type StubTranscriber struct{}

func (s *StubTranscriber) Transcribe(_ context.Context, meetingID uint64) (string, error) {
	return fmt.Sprintf("Транскрипция встречи %d", meetingID), nil
}
