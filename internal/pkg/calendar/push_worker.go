package calendar

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"bnn/internal/pkg/calendar/repo/postgres"

	"github.com/jackc/pgx/v5"
)

const (
	pushCheckInterval = 2 * time.Second
	pushBatchSize     = 20
	pushJobTimeout    = 20 * time.Second
	pushJobLease      = 30 * time.Second
	pushMaxAttempts   = 5
	pushRetryBase     = 5 * time.Second
)

func (s *Service) RunPushJobs(ctx context.Context) {
	ticker := time.NewTicker(pushCheckInterval)
	defer ticker.Stop()

	for ctx.Err() == nil {
		s.processPushJobs(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Service) processPushJobs(ctx context.Context) {
	cleanupCtx, cancel := context.WithTimeout(ctx, reminderTimeout)
	err := s.repo.DeleteExpiredPushJobs(cleanupCtx, reminderBatchSize)
	cancel()
	if err != nil && ctx.Err() == nil {
		slog.WarnContext(ctx, "Failed to delete expired calendar push jobs", "error", err)
	}

	for range pushBatchSize {
		if ctx.Err() != nil {
			return
		}
		processed, err := s.processNextPushJob(ctx)
		if err != nil {
			if ctx.Err() == nil {
				slog.ErrorContext(ctx, "Failed to process calendar push job", "error", err)
			}
			return
		}
		if !processed {
			return
		}
	}
}

func (s *Service) processNextPushJob(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, pushJobTimeout)
	defer cancel()

	claim, err := s.repo.ClaimPushJob(ctx, pushJobLease)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if claim.Attempt > pushMaxAttempts {
		return true, s.repo.DeletePushJob(ctx, claim)
	}

	job, err := s.repo.ReadPushJob(ctx, claim)
	if errors.Is(err, pgx.ErrNoRows) {
		return true, s.repo.DeletePushJob(ctx, claim)
	}
	if err != nil {
		return false, err
	}

	remaining := time.Until(job.ExpiresAt)
	if remaining <= 0 || !validPushEndpoint(job.Endpoint) {
		return true, s.repo.DeletePushJob(ctx, claim)
	}

	response, sendErr := s.push.send(ctx, job, remaining)
	if ctx.Err() != nil {
		return false, ctx.Err()
	}
	return true, s.finishPushJob(ctx, claim, job, response, sendErr)
}

func (s *Service) finishPushJob(ctx context.Context, claim postgres.PushClaim, job postgres.PushJob, response pushResponse, sendErr error) error {
	if sendErr == nil {
		switch {
		case response.statusCode >= http.StatusOK && response.statusCode < http.StatusMultipleChoices:
			return s.repo.DeletePushJob(ctx, claim)
		case response.statusCode == http.StatusNotFound || response.statusCode == http.StatusGone:
			return s.repo.DeleteGoneSubscription(ctx, claim, job)
		case response.statusCode != http.StatusRequestTimeout &&
			response.statusCode != http.StatusTooManyRequests &&
			response.statusCode < http.StatusInternalServerError:
			slog.WarnContext(ctx, "Calendar push was rejected", "job_id", claim.ID, "status", response.statusCode)
			return s.repo.DeletePushJob(ctx, claim)
		}
	}

	now := time.Now()
	delay := pushRetryDelay(claim.Attempt, response.retryAfter, now)
	if claim.Attempt >= pushMaxAttempts || !now.Add(delay).Before(job.ExpiresAt) {
		slog.WarnContext(ctx, "Calendar push attempts exhausted", "job_id", claim.ID, "status", response.statusCode)
		return s.repo.DeletePushJob(ctx, claim)
	}
	return s.repo.RetryPushJob(ctx, claim, delay)
}

func pushRetryDelay(attempt int32, retryAfter string, now time.Time) time.Duration {
	delay := pushRetryBase << (attempt - 1)
	if seconds, err := strconv.ParseInt(retryAfter, 10, 64); err == nil && seconds >= 0 {
		if seconds >= int64(pushJobLifetime/time.Second) {
			return pushJobLifetime
		}
		return max(delay, time.Duration(seconds)*time.Second)
	}
	if retryAt, err := http.ParseTime(retryAfter); err == nil {
		return max(delay, retryAt.Sub(now))
	}
	return delay
}
