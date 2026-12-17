package queue

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestMemoryBrokerPubSubAndRetry(t *testing.T) {
	b := NewMemoryBroker(16)
	if b.Name() != "memory" {
		t.Fatalf("Name = %q, want memory", b.Name())
	}
	if err := b.Healthy(context.Background()); err != nil {
		t.Fatalf("Healthy failed: %v", err)
	}

	encoded, err := Encode(map[string]any{"job_id": 2001, "application_id": "app_1"})
	if err != nil {
		t.Fatalf("Encode failed: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var attempts atomic.Int32
	done := make(chan Message, 1)
	consumer := b.NewConsumer("applications", "workers")
	go func() {
		_ = consumer.Run(ctx, func(_ context.Context, msg Message) error {
			if attempts.Add(1) == 1 {
				return errors.New("transient failure")
			}
			done <- msg
			return nil
		})
	}()

	if err := b.Publish(ctx, Message{Topic: "applications", Key: "app_1", Value: encoded}); err != nil {
		t.Fatalf("Publish failed: %v", err)
	}

	select {
	case msg := <-done:
		if msg.Key != "app_1" || string(msg.Value) != string(encoded) {
			t.Fatalf("unexpected delivered message: %+v", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for retried message")
	}

	if attempts.Load() != 2 {
		t.Fatalf("attempts = %d, want 2", attempts.Load())
	}

	if err := b.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if err := b.Publish(context.Background(), Message{Topic: "applications", Key: "app_2", Value: encoded}); err == nil {
		t.Fatal("expected error publishing to closed broker")
	}
}
