//go:build integration

package integration_test

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/stretchr/testify/require"
)

func TestRetryTranscribe(t *testing.T) {
	token := registerAndLogin(t)
	meetingID := createMeeting(t, token, "Встреча для retry", "")

	waitForStatus(t, token, meetingID, model.MeetingStatusCompleted)

	retryReq, _ := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/api/meeting/%d/retry?stage=transcribe", testServerURL, meetingID), nil)
	retryReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	retryResp, err := http.DefaultClient.Do(retryReq)
	require.NoError(t, err)
	retryResp.Body.Close()
	require.Equal(t, http.StatusAccepted, retryResp.StatusCode)

	waitForStatus(t, token, meetingID, model.MeetingStatusCompleted)
}

func TestRetryUnknownStage(t *testing.T) {
	token := registerAndLogin(t)
	meetingID := createMeeting(t, token, "Встреча для retry-bad-stage", "")

	retryReq, _ := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/api/meeting/%d/retry?stage=unknown", testServerURL, meetingID), nil)
	retryReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	retryResp, err := http.DefaultClient.Do(retryReq)
	require.NoError(t, err)
	retryResp.Body.Close()
	require.Equal(t, http.StatusBadRequest, retryResp.StatusCode)
}

func TestRetryMeetingNotFound(t *testing.T) {
	token := registerAndLogin(t)

	retryReq, _ := http.NewRequest(http.MethodPost,
		fmt.Sprintf("%s/api/meeting/%d/retry?stage=transcribe", testServerURL, uint64(999999)), nil)
	retryReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	retryResp, err := http.DefaultClient.Do(retryReq)
	require.NoError(t, err)
	retryResp.Body.Close()
	require.Equal(t, http.StatusNotFound, retryResp.StatusCode)
}
