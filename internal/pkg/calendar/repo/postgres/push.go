package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	uuid "github.com/satori/go.uuid"
)

type PushClaim struct {
	ID      int64
	Attempt int32
}

type PushJob struct {
	NotificationID        string
	NoteID                string
	UserID                string
	Endpoint              string
	PublicKey             string
	Auth                  string
	SubscriptionUpdatedAt time.Time
	ExpiresAt             time.Time
}

func (r *Repo) SaveSubscription(ctx context.Context, userID uuid.UUID, endpoint, publicKey, auth string) (bool, error) {
	tag, err := r.db.Exec(ctx, saveSubscriptionQuery, userID, endpoint, publicKey, auth)
	return tag.RowsAffected() != 0, err
}

func (r *Repo) DeleteSubscription(ctx context.Context, userID uuid.UUID, endpoint string) error {
	_, err := r.db.Exec(ctx, deleteSubscriptionQuery, userID, endpoint)
	return err
}

func (r *Repo) ClaimPushJob(ctx context.Context, lease time.Duration) (PushClaim, error) {
	var claim PushClaim
	err := r.db.QueryRow(ctx, claimPushJobQuery, interval(lease)).Scan(&claim.ID, &claim.Attempt)
	return claim, err
}

func (r *Repo) ReadPushJob(ctx context.Context, claim PushClaim) (PushJob, error) {
	var job PushJob
	err := r.db.QueryRow(ctx, readPushJobQuery, claim.ID, claim.Attempt).
		Scan(&job.NotificationID, &job.NoteID, &job.UserID, &job.Endpoint, &job.PublicKey, &job.Auth,
			&job.SubscriptionUpdatedAt, &job.ExpiresAt)
	return job, err
}

func (r *Repo) DeletePushJob(ctx context.Context, claim PushClaim) error {
	_, err := r.db.Exec(ctx, deletePushJobQuery, claim.ID, claim.Attempt)
	return err
}

func (r *Repo) RetryPushJob(ctx context.Context, claim PushClaim, delay time.Duration) error {
	_, err := r.db.Exec(ctx, retryPushJobQuery, claim.ID, claim.Attempt, interval(delay))
	return err
}

func (r *Repo) DeleteGoneSubscription(ctx context.Context, claim PushClaim, job PushJob) error {
	tag, err := r.db.Exec(ctx, deleteGoneSubscriptionQuery, claim.ID, claim.Attempt,
		job.UserID, job.SubscriptionUpdatedAt)
	if err != nil || tag.RowsAffected() != 0 {
		return err
	}
	return r.DeletePushJob(ctx, claim)
}

func (r *Repo) DeleteExpiredPushJobs(ctx context.Context, limit int) error {
	_, err := r.db.Exec(ctx, deleteExpiredPushJobsQuery, limit)
	return err
}

func interval(duration time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: duration.Microseconds(), Valid: true}
}
