package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"syscall"

	"github.com/SlawaBE/go-final-diploma/internal/client"
	"github.com/SlawaBE/go-final-diploma/internal/model"
	"golang.org/x/term"
)

const defaultServerAddress = "http://localhost:8080"

const usage = `Usage:
  cli <command> [arguments]

Commands:
  start                          register a new user (interactive login and password)
  load <filename> <title> <description>
                                 upload an audio file and create a meeting
  list                           list your meetings
  get <id>                       show meeting details (and summary if ready)
  find <keyword>                 search meetings by keyword in summary
  retry <id>                     retry meeting processing (from transcription)

Environment:
  SERVER_ADDRESS                 server address (default http://localhost:8080)
  CLI_LOGIN                      login for all commands except start
  CLI_PASSWORD                   password for all commands except start
`

type app struct {
	newClient  func(baseURL string) (*client.Client, error)
	stdin      io.Reader
	stdout     io.Writer
	stderr     io.Writer
	serverAddr string
	readSecret func(prompt string) ([]byte, error)
}

func main() {
	application := &app{
		newClient:  client.New,
		stdin:      os.Stdin,
		stdout:     os.Stdout,
		stderr:     os.Stderr,
		serverAddr: envOr("SERVER_ADDRESS", defaultServerAddress),
		readSecret: readSecret,
	}

	if err := application.run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func (a *app) run(args []string) error {
	if len(args) == 0 {
		fmt.Fprint(a.stdout, usage)
		return nil
	}

	switch args[0] {
	case "start":
		return a.start(args[1:])
	case "load":
		return a.withCredentials(func(c *client.Client) error {
			return a.load(c, args[1:])
		})
	case "list":
		return a.withCredentials(func(c *client.Client) error {
			return a.list(c, args[1:])
		})
	case "get":
		return a.withCredentials(func(c *client.Client) error {
			return a.get(c, args[1:])
		})
	case "find":
		return a.withCredentials(func(c *client.Client) error {
			return a.find(c, args[1:])
		})
	case "retry":
		return a.withCredentials(func(c *client.Client) error {
			return a.retry(c, args[1:])
		})
	default:
		fmt.Fprint(a.stdout, usage)
		return fmt.Errorf("unknown command: %s", args[0])
	}
}

func (a *app) start(args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("start takes no arguments")
	}

	login, err := a.promptLogin()
	if err != nil {
		return err
	}
	password, err := a.readSecret("Password: ")
	if err != nil {
		return fmt.Errorf("read password: %w", err)
	}

	c, err := a.newClient(a.serverAddr)
	if err != nil {
		return err
	}

	if err := c.Register(login, string(password)); err != nil {
		if isAlreadyRegistered(err) {
			return fmt.Errorf("register: login %q is already registered", login)
		}
		return fmt.Errorf("register: %w", err)
	}

	fmt.Fprintln(a.stdout, "Registration succeeded.")
	return nil
}

func (a *app) load(c *client.Client, args []string) error {
	if len(args) != 3 {
		return fmt.Errorf("usage: cli load <filename> <title> <description>")
	}

	filename, title, description := args[0], args[1], args[2]

	id, err := c.CreateMeeting(title, description, filename)
	if err != nil {
		return fmt.Errorf("load: %w", err)
	}

	fmt.Fprintf(a.stdout, "Meeting created, id=%d\n", id)
	return nil
}

func (a *app) list(c *client.Client, args []string) error {
	if len(args) != 0 {
		return fmt.Errorf("list takes no arguments")
	}

	meetings, err := c.ListMeetings()
	if err != nil {
		return fmt.Errorf("list: %w", err)
	}

	return printMeetings(a.stdout, meetings)
}

func (a *app) get(c *client.Client, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: cli get <id>")
	}

	id, err := parseID(args[0])
	if err != nil {
		return err
	}

	meeting, err := c.GetMeeting(id)
	if err != nil {
		return fmt.Errorf("get: %w", err)
	}

	printMeetingDetails(a.stdout, meeting)

	summary, err := c.GetSummary(id)
	if err != nil {
		return fmt.Errorf("get summary: %w", err)
	}

	if summary == nil {
		fmt.Fprintln(a.stdout, "Summary: not ready yet")
		return nil
	}

	fmt.Fprintf(a.stdout, "Summary (%s):\n%s\n", summary.CreatedAt, summary.Summary)
	return nil
}

func (a *app) find(c *client.Client, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: cli find <keyword>")
	}

	meetings, err := c.SearchMeetings(args[0])
	if err != nil {
		return fmt.Errorf("find: %w", err)
	}

	if len(meetings) == 0 {
		fmt.Fprintln(a.stdout, "Nothing found")
		return nil
	}

	return printMeetings(a.stdout, meetings)
}

func (a *app) retry(c *client.Client, args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: cli retry <id>")
	}

	id, err := parseID(args[0])
	if err != nil {
		return err
	}

	if err := c.Retry(id); err != nil {
		return fmt.Errorf("retry: %w", err)
	}

	fmt.Fprintln(a.stdout, "Retry accepted")
	return nil
}

func (a *app) withCredentials(fn func(*client.Client) error) error {
	login := os.Getenv("CLI_LOGIN")
	password := os.Getenv("CLI_PASSWORD")
	if login == "" || password == "" {
		return errors.New("set CLI_LOGIN and CLI_PASSWORD environment variables")
	}

	c, err := a.newClient(a.serverAddr)
	if err != nil {
		return err
	}

	if err := c.Login(login, password); err != nil {
		return fmt.Errorf("login: %w", err)
	}

	return fn(c)
}

func (a *app) promptLogin() (string, error) {
	fmt.Fprint(a.stdout, "Login: ")

	reader := bufio.NewReader(a.stdin)
	login, err := reader.ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read login: %w", err)
	}

	login = strings.TrimSpace(login)
	if login == "" {
		return "", errors.New("login must not be empty")
	}

	return login, nil
}

func printMeetings(w io.Writer, meetings []model.MeetingItem) error {
	if len(meetings) == 0 {
		fmt.Fprintln(w, "No meetings")
		return nil
	}

	fmt.Println("ID\tStatus\tTitle\tCreatedAt")

	for _, m := range meetings {
		line := fmt.Sprintf("%d\t%s\t%s\t%s", m.ID, m.Status, m.Title, m.CreatedAt)
		if m.ErrorMessage != nil {
			line += fmt.Sprintf("\terror: %s", *m.ErrorMessage)
		}
		fmt.Fprintln(w, line)
	}

	return nil
}

func printMeetingDetails(w io.Writer, m *model.MeetingGetResponse) {
	fmt.Fprintf(w, "ID:          %d\n", m.ID)
	fmt.Fprintf(w, "Title:       %s\n", m.Title)
	if m.Description != nil {
		fmt.Fprintf(w, "Description: %s\n", *m.Description)
	}
	fmt.Fprintf(w, "Status:      %s\n", m.Status)
	if m.ErrorMessage != nil {
		fmt.Fprintf(w, "Error:       %s\n", *m.ErrorMessage)
	}
	fmt.Fprintf(w, "Created:     %s\n", m.CreatedAt)
	fmt.Fprintf(w, "Updated:     %s\n", m.UpdatedAt)
}

func parseID(raw string) (uint64, error) {
	id, err := strconv.ParseUint(raw, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid id %q: %w", raw, err)
	}
	return id, nil
}

func isAlreadyRegistered(err error) bool {
	return strings.Contains(err.Error(), "conflict")
}

func readSecret(prompt string) ([]byte, error) {
	fmt.Fprint(os.Stdout, prompt)
	return term.ReadPassword(int(syscall.Stdin))
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
