package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"bnn/internal/pkg/calendar"
	calendarGen "bnn/internal/pkg/calendar/gen"

	assistantClient "bnn/internal/pkg/assistant/client"
	assistantDelivery "bnn/internal/pkg/assistant/delivery/http"
	assistantapi "bnn/internal/pkg/assistant/delivery/http/api"
	attachmentsClient "bnn/internal/pkg/attachments/client"
	attachmentsDelivery "bnn/internal/pkg/attachments/delivery/http"
	attachmentsapi "bnn/internal/pkg/attachments/delivery/http/api"
	authClient "bnn/internal/pkg/auth/client"
	authDelivery "bnn/internal/pkg/auth/delivery/http"
	authapi "bnn/internal/pkg/auth/delivery/http/api"
	"bnn/internal/pkg/coderun"
	"bnn/internal/pkg/exportpdf"
	"bnn/internal/pkg/logger"
	bnnmcp "bnn/internal/pkg/mcp"
	"bnn/internal/pkg/metrics"
	"bnn/internal/pkg/middleware"
	notesClient "bnn/internal/pkg/notes/client"
	notesDelivery "bnn/internal/pkg/notes/delivery/http"
	notesapi "bnn/internal/pkg/notes/delivery/http/api"
	"bnn/internal/pkg/noteshare"
	sharegen "bnn/internal/pkg/noteshare/gen"
	"bnn/internal/pkg/swagger"
	tagsClient "bnn/internal/pkg/tags/client"
	tagsDelivery "bnn/internal/pkg/tags/delivery/http"
	tagsapi "bnn/internal/pkg/tags/delivery/http/api"
	"bnn/internal/pkg/utils/cookies"
	"bnn/internal/pkg/utils/grpcutil"
	"bnn/internal/pkg/utils/httpjson"
	ws "bnn/internal/pkg/websocket"

	"github.com/gorilla/mux"
	"github.com/joho/godotenv"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/samber/lo"
)

const (
	shutdownTimeout    = 5 * time.Second
	readHeaderTimeout  = 10 * time.Second
	idleTimeout        = 2 * time.Minute
	MaxRequestSize20MB = 20 << 20
	mcpPath            = "/mcp"

	defaultFrontendURL   = "http://localhost:3000"
	defaultAuthAddr      = "localhost:9001"
	defaultNotesAddr     = "localhost:9002"
	defaultAssistantAddr = "localhost:9004"
	metricsAddr          = ":9101"
)

func main() {
	if err := godotenv.Load(".env"); err != nil {
		slog.Warn("No .env file found, using system environment variables", "error", err)
	}

	ctx := context.Background()
	baseLogger := logger.New()
	slog.SetDefault(baseLogger)

	authConn, err := grpcutil.NewMTLSClient(
		lo.CoalesceOrEmpty(os.Getenv("AUTH_GRPC_ADDR"), defaultAuthAddr),
		"auth",
	)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create auth client", "error", err)
		os.Exit(1)
	}
	defer authConn.Close()

	notesConn, err := grpcutil.NewMTLSClient(
		lo.CoalesceOrEmpty(os.Getenv("NOTES_GRPC_ADDR"), defaultNotesAddr),
		"notes",
	)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create notes client", "error", err)
		os.Exit(1)
	}
	defer notesConn.Close()

	assistantConn, err := grpcutil.NewMTLSClient(
		lo.CoalesceOrEmpty(os.Getenv("ASSISTANT_GRPC_ADDR"), defaultAssistantAddr),
		"assistant",
	)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create assistant client", "error", err)
		os.Exit(1)
	}
	defer assistantConn.Close()

	authService := authClient.NewClient(authConn)
	notesService := notesClient.NewClient(notesConn)
	tagsService := tagsClient.NewClient(notesConn)
	attachmentsService := attachmentsClient.NewClient(notesConn)
	calendarService := calendarGen.NewCalendarClient(notesConn)
	assistantService := assistantClient.NewClient(assistantConn)

	pdfHandler, err := exportpdf.NewHandler(
		notesService,
		attachmentsService,
		lo.CoalesceOrEmpty(
			os.Getenv("GOTENBERG_URL"),
			"http://localhost:3000",
		),
	)
	if err != nil {
		slog.ErrorContext(
			ctx,
			"Failed to configure PDF export",
			"error", err,
		)
		os.Exit(1)
	}

	frontendURL := lo.CoalesceOrEmpty(os.Getenv("FRONTEND_URL"), defaultFrontendURL)

	shareOrigin := lo.CoalesceOrEmpty(os.Getenv("NOTE_SHARE_ORIGIN"), frontendURL)
	shareHTTP, err := noteshare.NewHTTP(sharegen.NewNoteSharesClient(notesConn), shareOrigin)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to configure note sharing", "error", err)
		os.Exit(1)
	}

	authHandler := authDelivery.NewHandler(authService, frontendURL)
	notesHandler := notesDelivery.NewHandler(notesService)
	tagsHandler := tagsDelivery.NewHandler(tagsService)
	attachmentsHandler := attachmentsDelivery.NewHandler(attachmentsService)
	assistantHandler := assistantDelivery.NewHandler(assistantService)

	corsMiddleware, err := middleware.NewCORS(os.Getenv("FRONTEND_ORIGIN"))
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create CORS middleware", "error", err)
		os.Exit(1)
	}

	wsHub := ws.NewHub(notesService)
	wsCtx, wsCancel := context.WithCancel(context.Background())
	defer wsCancel()
	wsDone := make(chan struct{})
	go func() { defer close(wsDone); wsHub.Run(wsCtx) }()
	go notesService.WatchNoteChanges(wsCtx, wsHub)

	wsHandler := ws.NewHandler(wsHub, os.Getenv("FRONTEND_ORIGIN"), notesService, authService)

	httpMetrics := metrics.NewHTTP(prometheus.DefaultRegisterer)
	mcpMetrics := metrics.NewMCP(prometheus.DefaultRegisterer)

	router := mux.NewRouter()
	router.Use(cookies.Middleware)
	router.Use(middleware.RequestID)
	router.Use(middleware.AccessLog(baseLogger))
	router.Use(middleware.Metrics(httpMetrics))
	router.Use(middleware.Recovery)

	shareHTTP.RegisterPublic(router)

	apiRouter := router.PathPrefix("/api").Subrouter()
	apiRouter.Use(authHandler.Middleware)
	apiRouter.Use(middleware.MaxBytesMiddleware(MaxRequestSize20MB))

	calendar.RegisterHTTP(
		apiRouter,
		calendarService,
	)

	shareHTTP.RegisterAuthenticated(apiRouter)
	apiRouter.HandleFunc(
		"/notes/import/markdown",
		notesHandler.ImportMarkdown,
	).Methods(http.MethodPost)

	codeRuns := coderun.NewHandler(
		notesService,
		os.Getenv("ONLINECOMPILER_API_KEY"),
		os.Getenv("CODE_RUN_SIGNING_KEY"),
	)
	apiRouter.HandleFunc("/notes/{id}/blocks/{blockID}/runs", codeRuns.Start).Methods(http.MethodPost)
	apiRouter.HandleFunc("/notes/{id}/blocks/{blockID}/runs/{runID}", codeRuns.Result).Methods(http.MethodGet)

	apiRouter.Handle(
		"/notes/{id}/export/pdf",
		pdfHandler,
	).Methods(http.MethodGet)

	apiRouter.HandleFunc(
		"/notes/{id}/export/markdown",
		notesHandler.ExportMarkdown,
	).Methods(http.MethodGet)

	apiRouter.HandleFunc("/ws/notes/{noteID}", wsHandler.ServeNoteWS).Methods(http.MethodGet)

	apiRouter.HandleFunc("/ai/chats/{chat_id}/messages", assistantHandler.SendAIMessage).Methods(http.MethodPost)
	apiRouter.HandleFunc("/ai/chats/{chat_id}/confirm", assistantHandler.ConfirmAITools).Methods(http.MethodPost)

	authapi.HandlerFromMux(authapi.NewStrictHandlerWithOptions(authHandler, nil, authapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpjson.RequestError,
		ResponseErrorHandlerFunc: httpjson.ResponseError,
	}), apiRouter)

	notesapi.HandlerFromMux(notesapi.NewStrictHandlerWithOptions(notesHandler, nil, notesapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpjson.RequestError,
		ResponseErrorHandlerFunc: httpjson.ResponseError,
	}), apiRouter)

	attachmentsapi.HandlerFromMux(attachmentsapi.NewStrictHandlerWithOptions(attachmentsHandler, nil, attachmentsapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpjson.RequestError,
		ResponseErrorHandlerFunc: httpjson.ResponseError,
	}), apiRouter)

	tagsapi.HandlerFromMux(tagsapi.NewStrictHandlerWithOptions(tagsHandler, nil, tagsapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpjson.RequestError,
		ResponseErrorHandlerFunc: httpjson.ResponseError,
	}), apiRouter)

	assistantapi.HandlerFromMux(assistantapi.NewStrictHandlerWithOptions(assistantHandler, nil, assistantapi.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  httpjson.RequestError,
		ResponseErrorHandlerFunc: httpjson.ResponseError,
	}), apiRouter)

	mcpHandler, err := bnnmcp.NewHandler(authService, notesService, tagsService, calendarService, mcpMetrics)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create MCP handler", "error", err)
		os.Exit(1)
	}
	router.PathPrefix(mcpPath).Handler(middleware.MCPCORS(mcpHandler))

	swagger.Register(router)

	server := http.Server{
		Addr:              ":5458",
		Handler:           middleware.SkipPrefix(mcpPath, corsMiddleware)(router),
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}

	metricsServer := metrics.NewServer(metricsAddr)

	go func() {
		slog.InfoContext(ctx, "Starting metrics server", "address", metricsAddr)
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "Metrics server failed", "error", err)
			os.Exit(1)
		}
	}()

	go func() {
		slog.InfoContext(ctx, "Starting server", "address", "http://localhost:5458")
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "Server failed", "error", err)
			os.Exit(1)
		}
	}()

	signalCh := make(chan os.Signal, 1)
	signal.Notify(signalCh, syscall.SIGINT, syscall.SIGTERM)

	sig := <-signalCh
	slog.InfoContext(ctx, "Received signal, shutting down", "signal", sig)

	wsCancel()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		slog.ErrorContext(ctx, "Server shutdown failed", "error", err)
		return
	}

	select {
	case <-wsDone:
	case <-shutdownCtx.Done():
		slog.WarnContext(ctx, "WebSocket shutdown deadline exceeded")
	}
	if err := metricsServer.Shutdown(shutdownCtx); err != nil {
		slog.ErrorContext(ctx, "Metrics server shutdown failed", "error", err)
		return
	}

	slog.InfoContext(ctx, "Server stopped")
}
