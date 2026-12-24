//go:build integration

package integration_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/SlawaBE/go-final-diploma/internal/model"
	"github.com/stretchr/testify/require"
)

func TestRegisterLoginLogout(t *testing.T) {
	token := registerAndLogin(t)
	require.NotEmpty(t, token)

	// Доступ с токеном разрешён
	req, _ := http.NewRequest(http.MethodGet, testServerURL+"/api/meeting/list", nil)
	req.AddCookie(&http.Cookie{Name: "token", Value: token})
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusNoContent, resp.StatusCode)

	// Доступ без токена запрещён
	reqNoAuth, _ := http.NewRequest(http.MethodGet, testServerURL+"/api/meeting/list", nil)
	respNoAuth, err := http.DefaultClient.Do(reqNoAuth)
	require.NoError(t, err)
	respNoAuth.Body.Close()
	require.Equal(t, http.StatusUnauthorized, respNoAuth.StatusCode)

	// Logout
	logoutReq, _ := http.NewRequest(http.MethodPost, testServerURL+"/api/user/logout", nil)
	logoutReq.AddCookie(&http.Cookie{Name: "token", Value: token})
	logoutResp, err := http.DefaultClient.Do(logoutReq)
	require.NoError(t, err)
	logoutResp.Body.Close()
	require.Equal(t, http.StatusOK, logoutResp.StatusCode)
}

func TestRegisterDuplicateLogin(t *testing.T) {
	login := "dup_" + sanitize(t.Name())
	password := "password123"
	body, _ := json.Marshal(model.RegisterUserRequest{Login: login, Password: password})

	// Первый ответ — 200
	req, _ := http.NewRequest(http.MethodPost, testServerURL+"/api/user/register", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)

	// Второй — 409 Conflict
	body2, _ := json.Marshal(model.RegisterUserRequest{Login: login, Password: password})
	req2, _ := http.NewRequest(http.MethodPost, testServerURL+"/api/user/register", bytes.NewReader(body2))
	req2.Header.Set("Content-Type", "application/json")
	resp2, err := http.DefaultClient.Do(req2)
	require.NoError(t, err)
	resp2.Body.Close()
	require.Equal(t, http.StatusConflict, resp2.StatusCode)
}
