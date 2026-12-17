//go:build integration

package service_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/config"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/migrate"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/queue"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/repository"
	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/service"
	"github.com/AbdelrahmanKhatab9/IOT_project/cache"
)

func TestPostgresAndRedisEndToEnd(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable"
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	db, err := repository.NewPostgres(ctx, dsn)
	if err != nil {
		t.Skipf("skipping integration test; postgres unavailable (%s): %v", dsn, err)
	}
	defer db.Close()

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("skipping integration test; redis unavailable (%s): %v", redisAddr, err)
	}

	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := migrate.Run(ctx, db.Pool(), migrationsDir); err != nil {
		t.Fatalf("migrate.Run failed: %v", err)
	}

	jobID := time.Now().UnixNano() % 1_000_000_000
	if jobID < 10000 {
		jobID += 10000
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_ = db.DeleteJob(cleanCtx, jobID)
		if keys, err := rdb.Keys(cleanCtx, fmt.Sprintf("job:%d:*", jobID)).Result(); err == nil && len(keys) > 0 {
			_ = rdb.Del(cleanCtx, keys...).Err()
		}
	})

	cfg := config.Load()
	cfg.QueueDriver = "memory"
	rc := cache.NewClient(rdb)
	broker := queue.NewMemoryBroker(128)
	defer broker.Close()

	svc := service.New(cfg, db, nil, rc, broker)
	title := "Integration Test Role"
	desc := "Go Kafka Redis"
	_, err = svc.CreateJob(ctx, models.JobUpsertInput{
		JobID:          &jobID,
		Title:          &title,
		Description:    &desc,
		RequiredSkills: []models.SkillRequirement{{Name: "go", Weight: 5, MustHave: true}},
	})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}

	appID := fmt.Sprintf("int_%d", jobID)
	_, err = svc.SubmitApplication(ctx, jobID, models.ApplicationInput{
		ApplicationID:   appID,
		Name:            "Integration Candidate",
		Email:           fmt.Sprintf("int_%d@example.com", jobID),
		CVText:          "Go Kafka Redis engineer",
		Skills:          []string{"go"},
		YearsExperience: 4,
		Education:       models.EduBachelor,
	}, nil)
	if err != nil {
		t.Fatalf("SubmitApplication: %v", err)
	}

	if err := svc.ProcessApplication(ctx, jobID, appID, false); err != nil {
		t.Fatalf("ProcessApplication: %v", err)
	}

	redisBoard, err := svc.Leaderboard(ctx, jobID, service.LeaderboardFilter{Limit: 10})
	if err != nil {
		t.Fatalf("Leaderboard (redis): %v", err)
	}
	if len(redisBoard.Items) != 1 || redisBoard.Items[0].ApplicationID != appID {
		t.Fatalf("unexpected redis leaderboard: %+v", redisBoard)
	}

	// Verify PostgreSQL fallback matches Redis order.
	noRedisSvc := service.New(cfg, db, nil, nil, broker)
	pgBoard, err := noRedisSvc.Leaderboard(ctx, jobID, service.LeaderboardFilter{Limit: 10})
	if err != nil {
		t.Fatalf("Leaderboard (postgres fallback): %v", err)
	}
	if len(pgBoard.Items) != 1 || pgBoard.Items[0].ApplicationID != appID {
		t.Fatalf("postgres fallback mismatch: %+v", pgBoard)
	}
}

func TestScalePagination600Applications(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:postgres@localhost:5432/smart_hiring?sslmode=disable"
	}
	redisAddr := os.Getenv("REDIS_ADDR")
	if redisAddr == "" {
		redisAddr = "localhost:6379"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	db, err := repository.NewPostgres(ctx, dsn)
	if err != nil {
		t.Skipf("skipping scale test; postgres unavailable: %v", err)
	}
	defer db.Close()

	rdb := redis.NewClient(&redis.Options{Addr: redisAddr})
	defer rdb.Close()
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("skipping scale test; redis unavailable: %v", err)
	}

	migrationsDir := filepath.Join("..", "..", "migrations")
	if err := migrate.Run(ctx, db.Pool(), migrationsDir); err != nil {
		t.Fatalf("migrate.Run failed: %v", err)
	}

	jobID := int64(990000 + (time.Now().UnixNano() % 10000))
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_ = db.DeleteJob(cleanCtx, jobID)
		if keys, err := rdb.Keys(cleanCtx, fmt.Sprintf("job:%d:*", jobID)).Result(); err == nil && len(keys) > 0 {
			_ = rdb.Del(cleanCtx, keys...).Err()
		}
	})

	cfg := config.Load()
	cfg.QueueDriver = "memory"
	rc := cache.NewClient(rdb)
	broker := queue.NewMemoryBroker(128)
	defer broker.Close()
	svc := service.New(cfg, db, nil, rc, broker)

	title := "Scale Test 600 Role"
	desc := "Go Kafka Redis PostgreSQL distributed systems"
	_, err = svc.CreateJob(ctx, models.JobUpsertInput{
		JobID:          &jobID,
		Title:          &title,
		Description:    &desc,
		RequiredSkills: []models.SkillRequirement{{Name: "go", Weight: 5, MustHave: true}, {Name: "kafka", Weight: 3}},
	})
	if err != nil {
		t.Fatalf("CreateJob: %v", err)
	}

	// Bulk seed 600 scored applications directly for deterministic pagination measurement.
	const totalApps = 600
	base := time.Now().UTC().Add(-24 * time.Hour)
	for i := 0; i < totalApps; i++ {
		appID := fmt.Sprintf("scale_%d_%04d", jobID, i)
		score := float64((i * 17) % 101)
		if score == 100 {
			score = 99.5
		}
		_, err := db.Pool().Exec(ctx, `
			INSERT INTO applications (
				application_id, job_id, name, email, cv_text, cv_sha256,
				skills, years_experience, education, processing_status, score,
				matched_skills, missing_skills, knocked_out, decision, applied_at, scored_at, scored_version
			) VALUES (
				$1, $2, $3, $4, $5, $6,
				$7, 4, 'BACHELOR', 'SCORED', $8,
				ARRAY['go'], ARRAY['kafka'], FALSE, 'NEW', $9, $9, 1
			)`,
			appID, jobID,
			fmt.Sprintf("Candidate %04d", i),
			fmt.Sprintf("scale_%d_%04d@example.com", jobID, i),
			"Large CV body "+strings.Repeat("distributed systems Go Kafka Redis ", 100),
			fmt.Sprintf("%064x", i),
			[]string{"go"}, score, base.Add(time.Duration(i)*time.Second),
		)
		if err != nil {
			t.Fatalf("seed row %d: %v", i, err)
		}
		_, _ = rc.ApplyScore(ctx, cache.ScoreResult{
			JobID:         fmt.Sprintf("%d", jobID),
			ApplicationID: appID,
			JobVersion:    1,
			Score:         score,
			AppliedAt:     base.Add(time.Duration(i) * time.Second),
			BreakdownJSON: `{"skills":0.6}`,
		})
	}

	t0 := time.Now()
	p1, tCount, err := svc.ListApplications(ctx, jobID, repository.ApplicationFilter{Limit: 10, Offset: 0})
	dListP1 := time.Since(t0)
	if err != nil || len(p1) != 10 || tCount != totalApps {
		t.Fatalf("ListApplications page 1: len=%d total=%d err=%v", len(p1), tCount, err)
	}

	t0 = time.Now()
	p2, _, err := svc.ListApplications(ctx, jobID, repository.ApplicationFilter{Limit: 10, Offset: 10})
	dListP2 := time.Since(t0)
	if err != nil || len(p2) != 10 || p2[0].ApplicationID == p1[0].ApplicationID {
		t.Fatalf("ListApplications page 2 failed: len=%d err=%v", len(p2), err)
	}

	t0 = time.Now()
	p50, _, err := svc.ListApplications(ctx, jobID, repository.ApplicationFilter{Limit: 10, Offset: 490})
	dListP50 := time.Since(t0)
	if err != nil || len(p50) != 10 {
		t.Fatalf("ListApplications page 50 failed: len=%d err=%v", len(p50), err)
	}

	t0 = time.Now()
	rb1, err := svc.Leaderboard(ctx, jobID, service.LeaderboardFilter{Limit: 10, Offset: 0})
	dRedisP1 := time.Since(t0)
	if err != nil || len(rb1.Items) != 10 || rb1.Total != totalApps {
		t.Fatalf("Redis Leaderboard page 1: len=%d total=%d err=%v", len(rb1.Items), rb1.Total, err)
	}

	t0 = time.Now()
	rb2, err := svc.Leaderboard(ctx, jobID, service.LeaderboardFilter{Limit: 10, Offset: 10})
	dRedisP2 := time.Since(t0)
	if err != nil || len(rb2.Items) != 10 || rb2.Items[0].Rank != 11 {
		t.Fatalf("Redis Leaderboard page 2: len=%d rank0=%d err=%v", len(rb2.Items), rb2.Items[0].Rank, err)
	}

	t0 = time.Now()
	searchRes, err := svc.Leaderboard(ctx, jobID, service.LeaderboardFilter{Search: "Candidate 0555", Limit: 10, Offset: 0})
	dSearch := time.Since(t0)
	if err != nil || len(searchRes.Items) != 1 {
		t.Fatalf("Leaderboard search failed: len=%d err=%v", len(searchRes.Items), err)
	}

	t0 = time.Now()
	st, err := svc.JobStats(ctx, jobID)
	dStats := time.Since(t0)
	if err != nil || st.Applications["scored"] != totalApps {
		t.Fatalf("JobStats failed: err=%v stats=%+v", err, st)
	}

	t0 = time.Now()
	an, err := svc.Analytics(ctx, jobID)
	dAnalytics := time.Since(t0)
	if err != nil || an.Funnel["scored"] != totalApps {
		t.Fatalf("Analytics failed: err=%v analytics=%+v", err, an)
	}

	t.Logf("MEASURE_600_APPS list_p1=%s list_p2=%s list_p50=%s redis_board_p1=%s redis_board_p2=%s search=%s stats=%s analytics=%s",
		dListP1, dListP2, dListP50, dRedisP1, dRedisP2, dSearch, dStats, dAnalytics)
}
