package repository

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

func TestMongoDisabledGracefulBehavior(t *testing.T) {
	var m *Mongo
	ctx := context.Background()

	if m.Enabled() {
		t.Fatal("nil *Mongo must report Enabled() == false")
	}
	if err := m.SaveDocument(ctx, &models.CVDoc{ApplicationID: "APP-1"}); err == nil {
		t.Fatal("expected SaveDocument on nil *Mongo to return error")
	}
	if _, err := m.GetDocument(ctx, "APP-1"); err == nil {
		t.Fatal("expected GetDocument on nil *Mongo to return error")
	}
	if err := m.AppendHistory(ctx, &models.ExtractionHistory{ApplicationID: "APP-1"}); err != nil {
		t.Fatalf("AppendHistory on nil *Mongo should no-op cleanly, got %v", err)
	}
	hist, err := m.History(ctx, "APP-1", 5)
	if err != nil || hist != nil {
		t.Fatalf("History on nil *Mongo = (%v, %v), want (nil, nil)", hist, err)
	}
	if err := m.Health(ctx); err == nil {
		t.Fatal("expected Health on nil *Mongo to return error")
	}
	// Close must be nil-safe.
	m.Close(ctx)
}

func TestMongoIntegrationRoundtrip(t *testing.T) {
	uri := os.Getenv("MONGO_TEST_URI")
	if uri == "" {
		// Probe localhost:27017 briefly so local dev runs verify live indexes automatically.
		conn, err := net.DialTimeout("tcp", "127.0.0.1:27017", 350*time.Millisecond)
		if err != nil {
			t.Skip("MongoDB not reachable on 127.0.0.1:27017 and MONGO_TEST_URI not set")
		}
		_ = conn.Close()
		uri = "mongodb://127.0.0.1:27017"
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbName := "smart_hiring_mongo_test"
	m, err := NewMongo(ctx, uri, dbName)
	if err != nil {
		t.Skipf("MongoDB test instance unavailable (%s): %v", uri, err)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanCancel()
		_ = m.db.Drop(cleanCtx)
		m.Close(cleanCtx)
	})

	if !m.Enabled() {
		t.Fatal("connected *Mongo must report Enabled() == true")
	}
	if err := m.Health(ctx); err != nil {
		t.Fatalf("Health failed: %v", err)
	}

	longText := strings.Repeat("Go PostgreSQL MongoDB Redis Kafka. ", 20)
	doc := &models.CVDoc{
		ApplicationID:    "APP-TESTMONGO",
		JobID:            2001,
		OriginalFilename: "candidate_cv.pdf",
		FileType:         "application/pdf",
		SizeBytes:        24576,
		ExtractionStatus: "SUCCESS",
		Pages:            2,
		ExtractedText:    longText,
		Metadata:         map[string]string{"source": "test"},
	}
	if err := m.SaveDocument(ctx, doc); err != nil {
		t.Fatalf("SaveDocument failed: %v", err)
	}
	// Upsert same application_id cleanly replaces without duplicate error.
	doc.Pages = 3
	if err := m.SaveDocument(ctx, doc); err != nil {
		t.Fatalf("SaveDocument upsert failed: %v", err)
	}

	got, err := m.GetDocument(ctx, "APP-TESTMONGO")
	if err != nil {
		t.Fatalf("GetDocument failed: %v", err)
	}
	if got.ApplicationID != "APP-TESTMONGO" || got.Pages != 3 || got.OriginalFilename != "candidate_cv.pdf" {
		t.Fatalf("unexpected GetDocument result: %+v", got)
	}
	if len([]rune(got.Excerpt)) != 400 {
		t.Fatalf("expected 400-rune excerpt, got %d", len([]rune(got.Excerpt)))
	}

	if _, err := m.GetDocument(ctx, "APP-MISSING"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected ErrNotFound for missing document, got %v", err)
	}

	// Extraction history stores multiple versions sorted newest-first.
	for _, v := range []int{1, 2} {
		if err := m.AppendHistory(ctx, &models.ExtractionHistory{
			ApplicationID:   "APP-TESTMONGO",
			JobID:           2001,
			Version:         v,
			Status:          "SCORED",
			ExtractedSkills: []string{"go", "mongodb"},
			Experience:      4,
			Education:       "BACHELOR",
			Score:           float64(80 + v),
		}); err != nil {
			t.Fatalf("AppendHistory v%d failed: %v", v, err)
		}
	}
	hist, err := m.History(ctx, "APP-TESTMONGO", 10)
	if err != nil {
		t.Fatalf("History failed: %v", err)
	}
	if len(hist) != 2 || hist[0].Version != 2 || hist[1].Version != 1 {
		t.Fatalf("unexpected History order/count: %+v", hist)
	}
}
