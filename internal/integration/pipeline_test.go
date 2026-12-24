//go:build integration

package integration_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestFullPipeline(t *testing.T) {
	token := registerAndLogin(t)
	meetingID := createMeeting(t, token, "Интеграционный тест", "Проверка полного конвейера")

	waitForStatus(t, token, meetingID, model.MeetingStatusCompleted)

	// Транскрипция должна содержать текст whisper-stub
	transcriptReq, _ := http.NewRequest(http.MethodGet,
		fmt.Sprintf("%s/api/meeting/%d/transcript", testServerURL, meetingID), nil)
	transcriptReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	transcriptResp, err := http.DefaultClient.Do(transcriptReq)
	require.NoError(t, err)
	defer transcriptResp.Body.Close()
	require.Equal(t, http.StatusOK, transcriptResp.StatusCode)

	var transcript model.MeetingGetTranscriptResponse
	require.NoError(t, json.NewDecoder(transcriptResp.Body).Decode(&transcript))
	assert.Contains(t, transcript.FullText, "Тестовая транскрипция")

	// Выжимка должна содержать текст ollama-stub
	summaryReq, _ := http.NewRequest(http.MethodGet,
		fmt.Sprintf("%s/api/meeting/%d/summary", testServerURL, meetingID), nil)
	summaryReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	summaryResp, err := http.DefaultClient.Do(summaryReq)
	require.NoError(t, err)
	defer summaryResp.Body.Close()
	require.Equal(t, http.StatusOK, summaryResp.StatusCode)

	var summary model.MeetingGetSummaryResponse
	require.NoError(t, json.NewDecoder(summaryResp.Body).Decode(&summary))
	assert.Contains(t, summary.Summary, "Тестовая выжимка")

	// Встреча присутствует в списке
	listReq, _ := http.NewRequest(http.MethodGet, testServerURL+"/api/meeting/list", nil)
	listReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	listResp, err := http.DefaultClient.Do(listReq)
	require.NoError(t, err)
	defer listResp.Body.Close()
	require.Equal(t, http.StatusOK, listResp.StatusCode)

	body, _ := io.ReadAll(listResp.Body)
	assert.Contains(t, string(body), fmt.Sprintf(`"id":%d`, meetingID))
}

func TestSearchBySummary(t *testing.T) {
	token := registerAndLogin(t)
	meetingID := createMeeting(t, token, "Встреча для поиска", "Описание")

	waitForStatus(t, token, meetingID, model.MeetingStatusCompleted)

	// Ищем по фрагменту из фиксированного текста ollama-stub
	searchReq, _ := http.NewRequest(http.MethodGet,
		testServerURL+"/api/search?query="+urlEncode("Тестовая выжимка"), nil)
	searchReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	searchResp, err := http.DefaultClient.Do(searchReq)
	require.NoError(t, err)
	defer searchResp.Body.Close()
	require.Equal(t, http.StatusOK, searchResp.StatusCode)

	body, _ := io.ReadAll(searchResp.Body)
	assert.Contains(t, string(body), fmt.Sprintf(`"id":%d`, meetingID))
}
