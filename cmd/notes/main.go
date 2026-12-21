package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"

	"bnn/internal/pkg/calendar"
	calendarGen "bnn/internal/pkg/calendar/gen"

	"bnn/internal/pkg/noteshare"
	sharegen "bnn/internal/pkg/noteshare/gen"

	attachmentsGrpc "bnn/internal/pkg/attachments/delivery/grpc"
	attachmentsGen "bnn/internal/pkg/attachments/delivery/grpc/gen"
	attachmentsRepo "bnn/internal/pkg/attachments/repo/postgres"
	attachmentsFiles "bnn/internal/pkg/attachments/repo/s3"
	attachmentsUsecase "bnn/internal/pkg/attachments/usecase"
	authClient "bnn/internal/pkg/auth/client"
	"bnn/internal/pkg/database"
	"bnn/internal/pkg/logger"
	"bnn/internal/pkg/metrics"
	notesGrpc "bnn/internal/pkg/notes/delivery/grpc"
	notesGen "bnn/internal/pkg/notes/delivery/grpc/gen"
	notesRepo "bnn/internal/pkg/notes/repo/postgres"
	notesUsecase "bnn/internal/pkg/notes/usecase"
	"bnn/internal/pkg/s3"
	tagsGrpc "bnn/internal/pkg/tags/delivery/grpc"
	tagsGen "bnn/internal/pkg/tags/delivery/grpc/gen"
	tagsRepo "bnn/internal/pkg/tags/repo/postgres"
	tagsUsecase "bnn/internal/pkg/tags/usecase"
	"bnn/internal/pkg/utils/env"
	"bnn/internal/pkg/utils/grpcutil"

	"github.com/joho/godotenv"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/samber/lo"
)

const (
	grpcAddr           = ":9002"
	metricsAddr        = ":9103"
	shutdownTimeout    = 5 * time.Second
	defaultAuthAddr    = "localhost:9001"
	defaultFrontendURL = "http://localhost:3000"
	defaultInviteTTL   = 7 * 24 * time.Hour
	defaultShareTTL    = 7 * 24 * time.Hour
)

func main() {
	if err := godotenv.Load(".env"); err != nil {
		slog.Warn("No .env file found, using system environment variables", "error", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := logger.New()
	slog.SetDefault(log)

	db, err := database.NewPool(ctx, env.Must("DATABASE_URL"), log)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer db.Close()

	authAddr := lo.CoalesceOrEmpty(os.Getenv("AUTH_GRPC_ADDR"), defaultAuthAddr)
	authConn, err := grpcutil.NewMTLSClient(authAddr, "auth")
	if err != nil {
		slog.ErrorContext(ctx, "Failed to connect to auth service", "error", err)
		os.Exit(1)
	}
	defer authConn.Close()

	authService := authClient.NewClient(authConn)

	minioClient, err := s3.Connect(s3.Config{
		Endpoint:  env.Must("S3_ENDPOINT"),
		AccessKey: env.Must("S3_ACCESS_KEY"),
		SecretKey: env.Must("S3_SECRET_KEY"),
	})
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create S3 client", "error", err)
		os.Exit(1)
	}

	attachmentsStorage, err := attachmentsFiles.NewRepo(ctx, minioClient, env.Must("S3_ATTACHMENTS_BUCKET"))
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create attachments storage", "error", err)
		os.Exit(1)
	}

	headerStorage, err := s3.NewPublicBucket(ctx, minioClient, env.Must("S3_HEADERS_BUCKET"))
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create headers storage", "error", err)
		os.Exit(1)
	}

	iconStorage, err := s3.NewPublicBucket(ctx, minioClient, env.Must("S3_NOTE_ICONS_BUCKET"))
	if err != nil {
		slog.ErrorContext(ctx, "Failed to create note icons storage", "error", err)
		os.Exit(1)
	}

	grpcMetrics := metrics.NewGRPC(prometheus.DefaultRegisterer)
	server, err := grpcutil.NewMTLSServer(grpcMetrics)
	if err != nil {
		slog.ErrorContext(ctx, "Failed to configure gRPC mTLS", "error", err)
		os.Exit(1)
	}

	mergeWindow := env.Duration("NOTIFICATION_MERGE_WINDOW", database.DefaultMergeWindow)
	repo := notesRepo.NewRepo(db).WithMergeWindow(mergeWindow)
	notesUC, err := notesUsecase.NewUsecaseWithInvites(
		repo, authService,
		env.Must("NOTE_INVITE_SECRET"), lo.CoalesceOrEmpty(os.Getenv("FRONTEND_URL"), defaultFrontendURL),
		env.Duration("NOTE_INVITE_TTL", defaultInviteTTL),
	)

	if err != nil {
		slog.ErrorContext(ctx, "Invalid note invite configuration", "error", err)
		os.Exit(1)
	}
	notesUC.SetHeaderStorage(headerStorage)
	notesUC.SetIconStorage(iconStorage)
	notesHandler := notesGrpc.NewHandler(notesUC)
	notesGen.RegisterNotesServer(server, notesHandler)
	sharegen.RegisterNoteSharesServer(
		server,
		noteshare.NewServer(
			repo,
			attachmentsStorage,
			headerStorage,
			iconStorage,
			env.Duration("NOTE_SHARE_TTL", defaultShareTTL),
		),
	)

	pushSender, err := calendar.NewPushSender(
		os.Getenv("CALENDAR_VAPID_PUBLIC_KEY"),
		os.Getenv("CALENDAR_VAPID_PRIVATE_KEY"),
		os.Getenv("CALENDAR_VAPID_CONTACT"),
	)
	if err != nil {
		slog.ErrorContext(
			ctx,
			"Invalid calendar push configuration",
			"error", err,
		)
		os.Exit(1)
	}

	calendarService := calendar.NewService(db, pushSender)

	calendarGen.RegisterCalendarServer(
		server,
		calendarService,
	)

	slog.InfoContext(
		ctx,
		"Calendar push configuration loaded",
		"enabled", calendarService.PushEnabled(),
	)

	var calendarWorkers sync.WaitGroup

	calendarWorkers.Go(func() {
		calendarService.RunReminders(ctx)
	})
	if calendarService.PushEnabled() {
		calendarWorkers.Go(func() {
			calendarService.RunPushJobs(ctx)
		})
	}

	defer func() {
		cancel()
		calendarWorkers.Wait()
	}()

	go notesHandler.ListenNoteChanges(ctx, env.Must("DATABASE_URL"))

	attachmentsUC := attachmentsUsecase.NewUsecase(attachmentsRepo.NewRepo(db).WithMergeWindow(mergeWindow), attachmentsStorage, notesUC)
	attachmentsGen.RegisterAttachmentsServer(server, attachmentsGrpc.NewHandler(attachmentsUC))

	tagsGen.RegisterTagsServer(server, tagsGrpc.NewHandler(
		tagsUsecase.NewUsecase(tagsRepo.NewRepo(db).WithMergeWindow(mergeWindow)),
	))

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
