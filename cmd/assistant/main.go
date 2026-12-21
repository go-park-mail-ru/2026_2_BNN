package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"time"

	"bnn/internal/pkg/aitools"
	assistantGrpc "bnn/internal/pkg/assistant/delivery/grpc"
	assistantGen "bnn/internal/pkg/assistant/delivery/grpc/gen"
	"bnn/internal/pkg/assistant/keycheck"
	"bnn/internal/pkg/assistant/llm"
	assistantRepo "bnn/internal/pkg/assistant/repo/postgres"
	assistantUsecase "bnn/internal/pkg/assistant/usecase"
	calendarGen "bnn/internal/pkg/calendar/gen"
	"bnn/internal/pkg/database"
	"bnn/internal/pkg/logger"
	"bnn/internal/pkg/metrics"
	notesClient "bnn/internal/pkg/notes/client"
	tagsClient "bnn/internal/pkg/tags/client"
	"bnn/internal/pkg/utils/env"
	"bnn/internal/pkg/utils/grpcutil"
	"bnn/internal/pkg/utils/secretbox"

	"github.com/joho/godotenv"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/samber/lo"
)

const (
	grpcAddr         = ":9004"
	metricsAddr      = ":9104"
	defaultNotesAddr = "localhost:9002"
	shutdownTimeout  = 5 * time.Second
)

func main() {
	if err := godotenv.Load(".env"); err != nil {
		slog.Warn("No .env file found, using system environment variables", "error", err)
	}

	ctx := context.Background()
	log := logger.New()
	slog.SetDefault(log)

	db, err := database.NewPool(ctx, env.Must("DATABASE_URL"), log)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	keyBox, err := secretbox.New(env.Must("AI_KEY_SECRET"))
	if err != nil {
		slog.ErrorContext(ctx, "Invalid AI_KEY_SECRET", "error", err)
		os.Exit(1)
	}

	notesConn, err := grpcutil.NewMTLSClient(lo.CoalesceOrEmpty(os.Getenv("NOTES_GRPC_ADDR"), defaultNotesAddr), "notes")
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create notes client", "error", err)
		os.Exit(1)
	}
	defer notesConn.Close()

	notesService := notesClient.NewClient(notesConn)
	tools, err := aitools.New(notesService, tagsClient.NewClient(notesConn), calendarGen.NewCalendarClient(notesConn))
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create AI tools", "error", err)
		os.Exit(1)
	}

	grpcMetrics := metrics.NewGRPC(prometheus.DefaultRegisterer)
	server, err := grpcutil.NewMTLSServer(grpcMetrics)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to configure gRPC mTLS", "error", err)
		os.Exit(1)
	}

	assistantUC := assistantUsecase.NewUsecase(
		assistantRepo.NewRepo(db),
		keycheck.New(),
		keyBox,
		llm.New(),
		notesService,
		tools,
		metrics.NewAssistant(prometheus.DefaultRegisterer),
	)
	assistantGen.RegisterAssistantServer(server, assistantGrpc.NewHandler(assistantUC))

	metricsServer := metrics.NewServer(metricsAddr)
	go func() {
		slog.InfoContext(ctx, "Starting metrics server", "address", metricsAddr)
		if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "Metrics server failed", "error", err)
			os.Exit(1)
		}
	}()
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		_ = metricsServer.Shutdown(shutdownCtx)
	}()

	if err := grpcutil.Serve(server, grpcAddr); err != nil {
		slog.ErrorContext(ctx, "gRPC server failed", "error", err)
		os.Exit(1)
	}
}
