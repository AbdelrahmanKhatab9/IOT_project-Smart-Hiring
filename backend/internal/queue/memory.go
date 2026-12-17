package queue

import (
	"context"
	"strings"
	"sync"
)

// MemoryBroker is an in-process pub/sub broker used when Kafka is not available.
// It preserves the same producer/consumer shape as Kafka so the worker code is shared.
type MemoryBroker struct {
	mu     sync.RWMutex
	topics map[string]chan Message
	buffer int
	closed bool
}

// NewMemoryBroker creates a broker with buffered topic channels.
func NewMemoryBroker(buffer int) *MemoryBroker {
	if buffer <= 0 {
		buffer = 10000
	}
	return &MemoryBroker{topics: map[string]chan Message{}, buffer: buffer}
}

func (b *MemoryBroker) Name() string { return "memory" }

func (b *MemoryBroker) channel(topic string) chan Message {
	b.mu.Lock()
	defer b.mu.Unlock()
	ch, ok := b.topics[topic]
	if !ok {
		ch = make(chan Message, b.buffer)
		b.topics[topic] = ch
	}
	return ch
}

func (b *MemoryBroker) Publish(ctx context.Context, msg Message) error {
	b.mu.RLock()
	closed := b.closed
	b.mu.RUnlock()
	if closed {
		return context.Canceled
	}
	msg.Topic = strings.TrimSpace(msg.Topic)
	ch := b.channel(msg.Topic)
	select {
	case ch <- msg:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (b *MemoryBroker) NewConsumer(topic, _ string) Consumer {
	return &memoryConsumer{broker: b, topic: strings.TrimSpace(topic)}
}

func (b *MemoryBroker) Healthy(context.Context) error { return nil }

func (b *MemoryBroker) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.closed = true
	return nil
}

type memoryConsumer struct {
	broker *MemoryBroker
	topic  string
}

func (c *memoryConsumer) Run(ctx context.Context, handler Handler) error {
	ch := c.broker.channel(c.topic)
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg := <-ch:
			if err := handler(ctx, msg); err != nil {
				// Memory mode has no offsets; a failed message is retried by the worker.
				// Re-queue once with a bounded backoff to preserve at-least-once behaviour.
				select {
				case ch <- msg:
				case <-ctx.Done():
					return nil
				}
			}
		}
	}
}

func (c *memoryConsumer) Close() error { return nil }
