package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/segmentio/kafka-go"
)

// KafkaBroker is the production driver.
type KafkaBroker struct {
	brokers []string
	writer  *kafka.Writer
	group   string
	dlq     string
	mu      sync.Mutex
	readers []*kafka.Reader
}

// NewKafkaBroker builds a Kafka broker and creates the topics if needed.
func NewKafkaBroker(ctx context.Context, brokers []string, group, dlq string, topics []string, partitions int) (*KafkaBroker, error) {
	if len(brokers) == 0 {
		return nil, errors.New("no kafka brokers configured")
	}
	w := &kafka.Writer{
		Addr:         kafka.TCP(brokers...),
		Balancer:     &kafka.LeastBytes{},
		RequiredAcks: kafka.RequireOne,
		BatchTimeout: 2 * time.Millisecond,
		Async:        false,
		Compression:  kafka.Snappy,
	}
	b := &KafkaBroker{brokers: brokers, writer: w, group: group, dlq: dlq}
	if partitions <= 0 {
		partitions = 1
	}
	b.ensureTopics(ctx, topics, partitions)
	return b, nil
}

// ensureTopics creates missing topics with the requested partitions.
func (b *KafkaBroker) ensureTopics(ctx context.Context, topics []string, partitions int) {
	client := &kafka.Client{Addr: kafka.TCP(b.brokers...), Timeout: 5 * time.Second}
	reqCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	meta, err := client.Metadata(reqCtx, &kafka.MetadataRequest{})
	if err != nil {
		slog.Warn("kafka metadata failed; topics will auto-create", "error", err)
		return
	}
	existing := map[string]bool{}
	for _, t := range meta.Topics {
		existing[t.Name] = true
	}
	var configs []kafka.TopicConfig
	for _, topic := range topics {
		if topic == "" || existing[topic] {
			continue
		}
		configs = append(configs, kafka.TopicConfig{
			Topic:             topic,
			NumPartitions:     partitions,
			ReplicationFactor: 1,
		})
	}
	if len(configs) == 0 {
		return
	}
	resp, err := client.CreateTopics(reqCtx, &kafka.CreateTopicsRequest{
		Addr:   kafka.TCP(b.brokers...),
		Topics: configs,
	})
	if err != nil {
		slog.Warn("kafka topic creation failed", "error", err)
		return
	}
	for topic, topicErr := range resp.Errors {
		if topicErr != nil {
			slog.Warn("kafka topic not created", "topic", topic, "error", topicErr)
		}
	}
	slog.Info("kafka topics ensured", "count", len(configs), "partitions", partitions)
}

func (b *KafkaBroker) Name() string { return "kafka" }

func (b *KafkaBroker) Publish(ctx context.Context, msg Message) error {
	return b.writer.WriteMessages(ctx, kafka.Message{
		Topic: msg.Topic,
		Key:   []byte(msg.Key),
		Value: msg.Value,
		Time:  time.Now(),
	})
}

func (b *KafkaBroker) NewConsumer(topic, group string) Consumer {
	if group == "" {
		group = b.group
	}
	r := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        b.brokers,
		GroupID:        group,
		Topic:          topic,
		MinBytes:       1,
		MaxBytes:       10 << 20,
		MaxWait:        500 * time.Millisecond,
		CommitInterval: time.Second,
		StartOffset:    kafka.FirstOffset,
		ErrorLogger:    kafka.LoggerFunc(func(format string, args ...any) { slog.Warn("kafka", "msg", fmt.Sprintf(format, args...)) }),
	})
	b.mu.Lock()
	b.readers = append(b.readers, r)
	b.mu.Unlock()
	return &kafkaConsumer{reader: r}
}

func (b *KafkaBroker) Healthy(ctx context.Context) error {
	if len(b.brokers) == 0 {
		return errors.New("no brokers")
	}
	d := net.Dialer{Timeout: 2 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", b.brokers[0])
	if err != nil {
		return err
	}
	return conn.Close()
}

func (b *KafkaBroker) Close() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var errs []error
	for _, r := range b.readers {
		errs = append(errs, r.Close())
	}
	errs = append(errs, b.writer.Close())
	return errors.Join(errs...)
}

type kafkaConsumer struct {
	reader *kafka.Reader
}

func (c *kafkaConsumer) Run(ctx context.Context, handler Handler) error {
	// Process up to 16 messages concurrently and rely on Reader's CommitInterval
	// via ReadMessage instead of blocking every message on a synchronous offset commit.
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		msg, err := c.reader.ReadMessage(ctx)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return nil
			}
			slog.Error("kafka fetch failed", "error", err)
			select {
			case <-time.After(time.Second):
			case <-ctx.Done():
				return nil
			}
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			return nil
		}
		wg.Add(1)
		go func(m kafka.Message) {
			defer wg.Done()
			defer func() { <-sem }()
			if err := handler(ctx, Message{Topic: m.Topic, Key: string(m.Key), Value: m.Value}); err != nil {
				slog.Error("handler failed; message will be retried by worker policy", "topic", m.Topic, "error", err)
			}
		}(msg)
	}
}

func (c *kafkaConsumer) Close() error { return c.reader.Close() }

// NewBroker chooses Kafka when reachable, otherwise falls back to memory.
func NewBroker(ctx context.Context, driver string, brokers []string, group, dlq string, topics []string, partitions int) Broker {
	if strings.EqualFold(driver, "kafka") && len(brokers) > 0 {
		b, err := NewKafkaBroker(ctx, brokers, group, dlq, topics, partitions)
		if err == nil {
			slog.Info("queue driver ready", "driver", "kafka", "brokers", brokers)
			return b
		}
		slog.Warn("kafka unavailable; falling back to in-memory queue", "error", err)
	}
	slog.Info("queue driver ready", "driver", "memory")
	return NewMemoryBroker(20000)
}
