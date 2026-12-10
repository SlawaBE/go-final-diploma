package processor

import (
	"context"
	"fmt"
)

type StubSummarizer struct{}

func (s *StubSummarizer) Summarize(_ context.Context, meetingID uint64) (string, error) {
	return fmt.Sprintf("Краткая выжимка встречи %d", meetingID), nil
}
