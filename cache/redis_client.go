package cache

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

var (
	ErrDuplicateApplication = errors.New("email has already applied or has a pending reservation for this job")
	ErrReservationMismatch  = errors.New("reservation token mismatch or expired")
)

const (
	JobCacheTTL         = 1 * time.Hour
	ApplicationCacheTTL = 30 * time.Minute
	PendingEmailTTL     = 300 // seconds
)

//go:embed scripts/reserve_email.lua
var reserveEmailLua string

//go:embed scripts/confirm_email.lua
var confirmEmailLua string

//go:embed scripts/release_email.lua
var releaseEmailLua string

type Client struct {
	rdb           *redis.Client
	reserveScript *redis.Script
	confirmScript *redis.Script
	releaseScript *redis.Script
}

func NewClient(rdb *redis.Client) *Client {
	return &Client{
		rdb:           rdb,
		reserveScript: redis.NewScript(reserveEmailLua),
		confirmScript: redis.NewScript(confirmEmailLua),
		releaseScript: redis.NewScript(releaseEmailLua),
	}
}

// Key builders
func JobKey(jobID string) string {
	return fmt.Sprintf("job:%s", strings.TrimSpace(jobID))
}

func ApplicationKey(appID string) string {
	return fmt.Sprintf("app:%s", strings.TrimSpace(appID))
}

func DedupEmailKey(jobID, email string) string {
	normalizedEmail := strings.ToLower(strings.TrimSpace(email))
	return fmt.Sprintf("dedup:job:%s:email:%s", strings.TrimSpace(jobID), normalizedEmail)
}

// Job caching helpers
func (c *Client) SetJobCache(ctx context.Context, jobID string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, JobKey(jobID), data, JobCacheTTL).Err()
}

func (c *Client) GetJobCache(ctx context.Context, jobID string, dest any) (bool, error) {
	val, err := c.rdb.Get(ctx, JobKey(jobID)).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(val), dest)
}

// Application caching helpers
func (c *Client) SetApplicationCache(ctx context.Context, appID string, payload any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, ApplicationKey(appID), data, ApplicationCacheTTL).Err()
}

func (c *Client) GetApplicationCache(ctx context.Context, appID string, dest any) (bool, error) {
	val, err := c.rdb.Get(ctx, ApplicationKey(appID)).Result()
	if errors.Is(err, redis.Nil) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal([]byte(val), dest)
}

// Atomic email reservation workflow
func (c *Client) ReserveEmail(ctx context.Context, jobID, email, token string) error {
	key := DedupEmailKey(jobID, email)
	val := fmt.Sprintf("PENDING:%s", token)

	res, err := c.reserveScript.Run(ctx, c.rdb, []string{key}, val, PendingEmailTTL).Int()
	if err != nil {
		return err
	}
	if res == 0 {
		return ErrDuplicateApplication
	}
	return nil
}

func (c *Client) ConfirmEmail(ctx context.Context, jobID, email, token, applicationID string) error {
	key := DedupEmailKey(jobID, email)
	expected := fmt.Sprintf("PENDING:%s", token)
	confirmed := fmt.Sprintf("CONFIRMED:%s", applicationID)

	res, err := c.confirmScript.Run(ctx, c.rdb, []string{key}, expected, confirmed).Int()
	if err != nil {
		return err
	}
	if res == 0 {
		return ErrReservationMismatch
	}
	return nil
}

func (c *Client) ReleaseEmail(ctx context.Context, jobID, email, token string) error {
	key := DedupEmailKey(jobID, email)
	expected := fmt.Sprintf("PENDING:%s", token)

	res, err := c.releaseScript.Run(ctx, c.rdb, []string{key}, expected).Int()
	if err != nil {
		return err
	}
	if res == 0 {
		return ErrReservationMismatch
	}
	return nil
}