package server

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/SlawaBE/go-final-diploma/internal/config"
	"github.com/SlawaBE/go-final-diploma/internal/db"
	"github.com/SlawaBE/go-final-diploma/internal/handler"
	"github.com/SlawaBE/go-final-diploma/internal/logger"
	"github.com/SlawaBE/go-final-diploma/internal/middleware"
	"github.com/SlawaBE/go-final-diploma/internal/processor"
	"github.com/SlawaBE/go-final-diploma/internal/repository"
	"github.com/SlawaBE/go-final-diploma/internal/service"
	"github.com/SlawaBE/go-final-diploma/internal/storage"
)

type App struct {
	httpServer *http.Server
}

func NewApp(config.Config) *App {
	return &App{}
}

func (a *App) Run(config config.Config) error {
	if err := logger.Initialize(config.LogLevel); err != nil {
		return fmt.Errorf("error initializing logger: %w", err)
	}
	logger.Log.Info("Logger has been initialized")
	logger.Log.Info("Starting server")

	database, err := a.initDatabase(config)
	if err != nil {
		return fmt.Errorf("error initializing database: %w", err)
	}
	defer database.Close()
	logger.Log.Info("Database has been initialized")

	fileStorage, err := storage.NewLocalStorage(config.LocalStoragePath)
	if err != nil {
		logger.Log.Error("Error create local storage", logger.Err(err))
		return fmt.Errorf("error create local storage: %w", err)
	}

	appCtx, appCtxStop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer appCtxStop()

	processor := a.initProcessor(database, config, fileStorage)
	processor.Start(appCtx)
	go func() {
		if err := processor.Recover(appCtx); err != nil {
			logger.Log.Error("Error recovering unfinished meetings", logger.Err(err))
		}
	}()

	const workerWaitTimeout = 15 * time.Second
	defer func() {
		logger.Log.Info("Waiting for processing workers to finish")
		waitDone := make(chan struct{})
		go func() {
			defer close(waitDone)
			processor.Wait()
		}()

		timer := time.NewTimer(workerWaitTimeout)
		defer timer.Stop()
		select {
		case <-waitDone:
		case <-timer.C:
			logger.Log.Warn("Processing workers did not finish in time",
				"suggest", "unfinished meetings will be picked up by Recover at next start",
			)
		}
	}()

	var r http.Handler = a.initRouter(database, config, fileStorage, processor)
	r = middleware.GZip(r)
	r = middleware.RequestLogger(r)
	logger.Log.Info("Router has been initialized")

	a.httpServer = &http.Server{
		Addr:              config.ServerAddress,
		Handler:           r,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		logger.Log.Info("Server started")
		if err := a.httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Log.Error("Server error", "err", err)
			serverErr <- err
			appCtxStop()
		}
	}()

	<-appCtx.Done()
	select {
	case err := <-serverErr:
		return fmt.Errorf("error http-server: %w", err)
	default:
	}
	logger.Log.Info("Graceful shutdown")

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer shutdownCancel()

	if err := a.httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Log.Error("Server shutdown error", logger.Err(err))
		if closeErr := a.httpServer.Close(); closeErr != nil && !errors.Is(closeErr, http.ErrServerClosed) {
			logger.Log.Error("Server force close error", logger.Err(closeErr))
		}
	}

	logger.Log.Info("Server has been stopped")
	return nil
}

func (a *App) initDatabase(config config.Config) (*sql.DB, error) {
	if config.DatabaseURI == "" {
		logger.Log.Error("Database URI not set")
		return nil, fmt.Errorf("database URI not set")
	}
	database, err := db.NewDB(config.DatabaseURI)
	if err != nil {
		logger.Log.Error("Error open db connect", logger.Err(err))
		return nil, fmt.Errorf("error open db connect: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	err = database.PingContext(ctx)
	if err != nil {
		logger.Log.Error("Error ping database", logger.Err(err))
		return nil, fmt.Errorf("Error ping database: %w", err)
	}

	err = db.RunMigrations(database, config.DatabaseURI)
	if err != nil {
		logger.Log.Error("Error migration", logger.Err(err))
		return nil, fmt.Errorf("error migration: %w", err)
	}
	return database, nil
}

func (a *App) initProcessor(database *sql.DB, config config.Config, fileStorage handler.StorageService) *processor.Processor {
	mr := repository.NewMeetingRepository(database)

	var transcriber processor.Transcriber = &processor.StubTranscriber{}
	if config.WhisperURL != "" {
		transcriber = processor.NewWhisperTranscriber(mr, fileStorage, config.WhisperURL)
		logger.Log.Info("Using whisper server for transcription", "url", config.WhisperURL)
	} else {
		logger.Log.Warn("Whisper url is not set. using stub transcriber")
	}

	var summarizer processor.Summarizer = &processor.StubSummarizer{}
	if config.OllamaURL != "" {
		summarizer = processor.NewOllamaSummarizer(mr, config.OllamaURL, config.OllamaModel)
		logger.Log.Info("Using ollama server for summarization", "url", config.OllamaURL, "model", config.OllamaModel)
	} else {
		logger.Log.Warn("Ollama url is not set. using stub summarizer")
	}

	return processor.NewProcessor(
		mr,
		transcriber,
		summarizer,
		config.WorkersCount,
		config.QueueSize,
	)
}

func (a *App) initRouter(database *sql.DB, config config.Config, storage handler.StorageService, proc *processor.Processor) *http.ServeMux {
	r := http.NewServeMux()

	if config.JWTSecret == "" {
		logger.Log.Warn("JWT secret is not set. generate random")
		config.JWTSecret = rand.Text()
	}

	ts := service.NewTokenService(config.JWTSecret, time.Minute*30)
	ur := repository.NewUserRepository(database)
	mr := repository.NewMeetingRepository(database)

	registerHandler := handler.NewRegisterHandler(ur, ts)
	loginHandler := handler.NewLoginHandler(ur, ts)
	logoutHandler := handler.NewLogoutHandler()

	meetingListHandler := handler.NewListMeetingsHandler(mr)
	meetingSearchHandler := handler.NewMeetingSearchHandler(mr)
	meetingCreateHandler := handler.NewCreateMeetingHandler(mr, storage, proc, config.MaxUploadBytes)
	meetingGetHandler := handler.NewMeetingGetHandler(mr)
	meetingGetTranscriptHandler := handler.NewMeetingGetTranscriptHandler(mr)
	meetingGetSummaryHandler := handler.NewMeetingGetSummaryHandler(mr)
	meetingRetryHandler := handler.NewMeetingRetryHandler(mr, proc)

	authMiddleware := ts.CreateAuthMiddleware()

	r.Handle("POST /api/user/register", registerHandler)
	r.Handle("POST /api/user/login", loginHandler)
	r.Handle("POST /api/user/logout", authMiddleware(logoutHandler))

	r.Handle("GET /api/meeting/list", authMiddleware(meetingListHandler))
	r.Handle("GET /api/search", authMiddleware(meetingSearchHandler))
	r.Handle("POST /api/meeting/create", authMiddleware(meetingCreateHandler))
	r.Handle("GET /api/meeting/{id}", authMiddleware(meetingGetHandler))
	r.Handle("GET /api/meeting/{id}/transcript", authMiddleware(meetingGetTranscriptHandler))
	r.Handle("GET /api/meeting/{id}/summary", authMiddleware(meetingGetSummaryHandler))
	r.Handle("POST /api/meeting/{id}/retry", authMiddleware(meetingRetryHandler))

	staticPageHandler := handler.NewStaticPageHandler()
	r.Handle("GET /{$}", staticPageHandler)
	r.Handle("GET /style.css", staticPageHandler)
	r.Handle("GET /app.js", staticPageHandler)

	return r
}
