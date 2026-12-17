package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/AbdelrahmanKhatab9/IOT_project/backend/internal/models"
)

// Mongo stores flexible CV documents and extraction history.
// A nil *Mongo is a valid "disabled" store.
type Mongo struct {
	client      *mongo.Client
	db          *mongo.Database
	docs        *mongo.Collection
	history     *mongo.Collection
	connectedAt time.Time
}

// NewMongo connects to MongoDB. The caller may choose to continue without it.
func NewMongo(ctx context.Context, uri, dbName string) (*Mongo, error) {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(uri).SetServerSelectionTimeout(5*time.Second))
	if err != nil {
		return nil, fmt.Errorf("connect mongo: %w", err)
	}
	if err := client.Ping(ctx, nil); err != nil {
		_ = client.Disconnect(context.Background())
		return nil, fmt.Errorf("ping mongo: %w", err)
	}
	db := client.Database(dbName)
	m := &Mongo{
		client:      client,
		db:          db,
		docs:        db.Collection("cv_documents"),
		history:     db.Collection("cv_extraction_history"),
		connectedAt: time.Now().UTC(),
	}
	m.ensureIndexes(ctx)
	return m, nil
}

func (m *Mongo) ensureIndexes(ctx context.Context) {
	// Best-effort: index creation must never block startup.
	_, _ = m.docs.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "job_id", Value: 1}, {Key: "created_at", Value: -1}},
		Options: options.Index().SetName("idx_cv_job_created"),
	})
	_, _ = m.history.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "application_id", Value: 1}, {Key: "version", Value: -1}},
		Options: options.Index().SetName("idx_history_app_version"),
	})
}

// Enabled reports whether the store is usable.
func (m *Mongo) Enabled() bool { return m != nil && m.client != nil }

// SaveDocument upserts the CV document keyed by application id.
func (m *Mongo) SaveDocument(ctx context.Context, doc *models.CVDoc) error {
	if !m.Enabled() {
		return errors.New("mongo disabled")
	}
	if doc.CreatedAt.IsZero() {
		doc.CreatedAt = time.Now().UTC()
	}
	_, err := m.docs.ReplaceOne(ctx, bson.M{"_id": doc.ApplicationID}, doc, options.Replace().SetUpsert(true))
	return err
}

// GetDocument loads the CV document for an application.
func (m *Mongo) GetDocument(ctx context.Context, applicationID string) (*models.CVDoc, error) {
	if !m.Enabled() {
		return nil, errors.New("mongo disabled")
	}
	var doc models.CVDoc
	err := m.docs.FindOne(ctx, bson.M{"_id": applicationID}).Decode(&doc)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return doc.WithExcerpt(400), nil
}

// AppendHistory records a scoring/extraction audit entry.
func (m *Mongo) AppendHistory(ctx context.Context, h *models.ExtractionHistory) error {
	if !m.Enabled() {
		return nil
	}
	if h.CreatedAt.IsZero() {
		h.CreatedAt = time.Now().UTC()
	}
	_, err := m.history.InsertOne(ctx, h)
	return err
}

// History returns the newest extraction history entries for an application.
func (m *Mongo) History(ctx context.Context, applicationID string, limit int64) ([]models.ExtractionHistory, error) {
	if !m.Enabled() {
		return nil, nil
	}
	opts := options.Find().SetSort(bson.D{{Key: "version", Value: -1}}).SetLimit(limit)
	cursor, err := m.history.Find(ctx, bson.M{"application_id": applicationID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	var out []models.ExtractionHistory
	if err := cursor.All(ctx, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Health checks the MongoDB connection.
func (m *Mongo) Health(ctx context.Context) error {
	if !m.Enabled() {
		return errors.New("mongo disabled")
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return m.client.Ping(ctx, nil)
}

// Close disconnects the client.
func (m *Mongo) Close(ctx context.Context) {
	if m == nil || m.client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	_ = m.client.Disconnect(ctx)
}
