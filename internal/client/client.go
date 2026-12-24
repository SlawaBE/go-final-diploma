package client

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"

	"github.com/SlawaBE/go-final-diploma/internal/model"
)

var ErrNotFound = errors.New("meeting not found")

type Client struct {
	baseURL *url.URL
	http    *http.Client
}

func New(baseURL string) (*Client, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return nil, fmt.Errorf("invalid server address: %w", err)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return nil, fmt.Errorf("create cookie jar: %w", err)
	}

	return &Client{
		baseURL: parsed,
		http:    &http.Client{Jar: jar},
	}, nil
}

func (c *Client) Register(login, password string) error {
	return c.postJSON("/api/user/register", model.RegisterUserRequest{Login: login, Password: password})
}

func (c *Client) Login(login, password string) error {
	return c.postJSON("/api/user/login", model.LoginUserRequest{Login: login, Password: password})
}

func (c *Client) CreateMeeting(title, description, filePath string) (uint64, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return 0, fmt.Errorf("open audio file: %w", err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: close audio file: %v\n", err)
		}
	}()

	var buf bytes.Buffer
	form := multipart.NewWriter(&buf)

	if err := form.WriteField("title", title); err != nil {
		return 0, fmt.Errorf("encode form: %w", err)
	}
	if err := form.WriteField("description", description); err != nil {
		return 0, fmt.Errorf("encode form: %w", err)
	}

	part, err := form.CreateFormFile("file", path.Base(filePath))
	if err != nil {
		return 0, fmt.Errorf("encode form: %w", err)
	}
	if _, err = io.Copy(part, file); err != nil {
		return 0, fmt.Errorf("read audio file: %w", err)
	}
	if err = form.Close(); err != nil {
		return 0, fmt.Errorf("encode form: %w", err)
	}

	req, err := c.newRequest(http.MethodPost, "/api/meeting/create", nil)
	if err != nil {
		return 0, err
	}
	req.Body = io.NopCloser(bytes.NewReader(buf.Bytes()))
	req.ContentLength = int64(buf.Len())
	req.Header.Set("Content-Type", form.FormDataContentType())

	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("create meeting: %w", err)
	}
	defer resp.Body.Close()

	if err := checkResponse(resp); err != nil {
		return 0, fmt.Errorf("create meeting: %w", err)
	}

	var result model.MeetingCreateResponse
	if err := decodeJSON(resp.Body, &result); err != nil {
		return 0, fmt.Errorf("create meeting: %w", err)
	}

	return result.ID, nil
}

func (c *Client) ListMeetings() ([]model.MeetingItem, error) {
	return c.getMeetings("/api/meeting/list")
}

func (c *Client) SearchMeetings(query string) ([]model.MeetingItem, error) {
	endpoint := "/api/search?query=" + url.QueryEscape(query)
	return c.getMeetings(endpoint)
}

func (c *Client) GetMeeting(id uint64) (*model.MeetingGetResponse, error) {
	req, err := c.newRequest(http.MethodGet, "/api/meeting/"+strconv.FormatUint(id, 10), nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get meeting: %w", err)
	}
	defer resp.Body.Close()

	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("get meeting: %w", err)
	}

	var result model.MeetingGetResponse
	if err := decodeJSON(resp.Body, &result); err != nil {
		return nil, fmt.Errorf("get meeting: %w", err)
	}

	return &result, nil
}

func (c *Client) GetSummary(id uint64) (*model.MeetingGetSummaryResponse, error) {
	req, err := c.newRequest(http.MethodGet, fmt.Sprintf("/api/meeting/%d/summary", id), nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("get summary: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, nil
	}
	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("get summary: %w", err)
	}

	var result model.MeetingGetSummaryResponse
	if err := decodeJSON(resp.Body, &result); err != nil {
		return nil, fmt.Errorf("get summary: %w", err)
	}

	return &result, nil
}

func (c *Client) Retry(id uint64) error {
	req, err := c.newRequest(http.MethodPost, fmt.Sprintf("/api/meeting/%d/retry?stage=transcribe", id), nil)
	if err != nil {
		return err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("retry meeting: %w", err)
	}
	defer resp.Body.Close()

	return checkResponse(resp)
}

func (c *Client) getMeetings(endpoint string) ([]model.MeetingItem, error) {
	req, err := c.newRequest(http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("load meetings: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNoContent {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, nil
	}
	if err := checkResponse(resp); err != nil {
		return nil, fmt.Errorf("load meetings: %w", err)
	}

	var result []model.MeetingItem
	if err := decodeJSON(resp.Body, &result); err != nil {
		return nil, fmt.Errorf("load meetings: %w", err)
	}

	return result, nil
}

func (c *Client) postJSON(endpoint string, payload any) error {
	req, err := c.newRequest(http.MethodPost, endpoint, payload)
	if err != nil {
		return err
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("request %s: %w", endpoint, err)
	}
	defer resp.Body.Close()

	return checkResponse(resp)
}

func (c *Client) newRequest(method, endpoint string, payload any) (*http.Request, error) {
	target := *c.baseURL
	parsed, err := url.Parse(endpoint)
	if err != nil {
		return nil, fmt.Errorf("invalid endpoint: %w", err)
	}
	target.Path = path.Join(target.Path, parsed.Path)
	target.RawQuery = parsed.RawQuery

	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
		body = bytes.NewReader(data)
	}

	req, err := http.NewRequest(method, target.String(), body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	return req, nil
}

func checkResponse(resp *http.Response) error {
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))

	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return errors.New("unauthorized: check CLI_LOGIN and CLI_PASSWORD")
	case http.StatusNotFound:
		return fmt.Errorf("%w: %s", ErrNotFound, bodyText(body))
	case http.StatusConflict:
		return errors.New("conflict: login already taken or meeting is being processed")
	default:
		return fmt.Errorf("unexpected status %d: %s", resp.StatusCode, bodyText(body))
	}
}

func decodeJSON(reader io.Reader, target any) error {
	if err := json.NewDecoder(reader).Decode(target); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}
	return nil
}

func bodyText(body []byte) string {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return "<empty response>"
	}
	return trimmed
}
