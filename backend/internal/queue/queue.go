// Package queue abstracts Kafka with an in-memory fallback so the platform
// can run end-to-end without Docker while still using Kafka in production.
package queue

import (
	"context"
	"encoding/json"
)

// Message is one event on a topic.
type Message struct {
	Topic string
	Key   string
	Value []byte
}

// Handler processes one message. Returning an error triggers a retry.
type Handler func(ctx context.Context, msg Message) error

// Consumer blocks reading a topic until the context is cancelled.
type Consumer interface {
	Run(ctx context.Context, handler Handler) error
	Close() error
}

// Broker publishes and creates consumers.
type Broker interface {
	// Publish sends one message.
	Publish(ctx context.Context, msg Message) error
	// NewConsumer joins a consumer group for a topic.
	NewConsumer(topic, group string) Consumer
	// Healthy reports broker connectivity.
	Healthy(ctx context.Context) error
	// Name identifies the driver (kafka|memory).
	Name() string
	Close() error
}

// Encode marshals a payload for publishing.
func Encode(v any) ([]byte, error) { return json.Marshal(v) }
