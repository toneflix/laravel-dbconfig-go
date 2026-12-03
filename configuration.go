package dbconfig

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.laravel.com/cache"
	"go.laravel.com/date"
	"go.laravel.com/db"
)

// CacheKey is the cache key that holds the built configuration.
const CacheKey = "laravel-dbconfig.configurations::build"

// chunkSize is how many rows are read per query when building the configuration.
const chunkSize = 500

// cacheFor is how long the built configuration stays cached. Every write
// clears it, so it only needs to outlive the process.
const cacheFor = 10 * 365 * 24 * time.Hour

// ErrNotFound matches the error returned when no option has the key.
var ErrNotFound = errors.New("dbconfig: configuration option not found")

// NotFoundError is returned when no option is stored under Key.
type NotFoundError struct {
	Key string
}

func (e *NotFoundError) Error() string {
	return e.Key + " is not a valid configuration option"
}

// Is makes NotFoundError match ErrNotFound.
func (e *NotFoundError) Is(target error) bool {
	return target == ErrNotFound
}

// Configuration is a row of the configurations table.
type Configuration struct {
	ID       int64   `json:"id"`
	Key      string  `json:"key"`
	Title    *string `json:"title"`
	Type     string  `json:"type"`
	Group    string  `json:"group"`
	Value    *string `json:"value"`
	Count    *int64  `json:"count"`
	Max      *int64  `json:"max"`
	Col      *int64  `json:"col"`
	Hint     *string `json:"hint"`
	Autogrow bool    `json:"autogrow"`
	Secret   bool    `json:"secret"`
	Choices  *string `json:"choices"`

	CreatedAt *time.Time `json:"-"`
	UpdatedAt *time.Time `json:"-"`
}

// table starts a query on the configured configurations table.
func table(ctx context.Context) *db.Query {
	return db.Table(From(ctx).cfg.Tables.Configurations)
}

// Find returns the option stored under key.
func Find(ctx context.Context, key string) (Configuration, error) {
	config, err := table(ctx).WhereEq("key", key).First[Configuration](ctx)
	if _, missing := errors.AsType[*db.NotFoundError](err); missing {
		return config, &NotFoundError{Key: key}
	}

	return config, err
}

// Exists reports whether an option is stored under key.
func Exists(ctx context.Context, key string) (bool, error) {
	return table(ctx).WhereEq("key", key).Exists(ctx)
}

// CastValue returns the option's value, cast by its type.
func (c Configuration) CastValue(ctx context.Context) (any, error) {
	if c.Type == "file" || c.Type == "files" {
		return resolveFiles(ctx, c)
	}

	return fromStored(c.Value, c.Type), nil
}

// Multiple reports whether the option takes several values, the counterpart
// of PHP's multiple attribute.
func (c Configuration) Multiple() bool {
	var choices []any
	if c.Choices != nil {
		_ = json.Unmarshal([]byte(*c.Choices), &choices)
	}

	count := int64(0)
	if c.Count != nil {
		count = *c.Count
	}

	return (len(choices) > 0 && c.Autogrow) || (c.Type == "array" && count > 0)
}

// setConfig stores several values and returns the rebuilt configuration. A
// secret keeps its stored value when it is set to the secret mask.
func setConfig(ctx context.Context, values map[string]any, loadSecret bool) (map[string]any, error) {
	for key, value := range values {
		if value == SecretMask {
			continue
		}

		if err := persistConfig(ctx, key, value); err != nil {
			return nil, err
		}
	}

	if err := forgetCache(ctx); err != nil {
		return nil, err
	}

	return build(ctx, loadSecret)
}

// persistConfig stores a single value, cast for the option's type.
func persistConfig(ctx context.Context, key string, value any) error {
	config, err := Find(ctx, key)
	if err != nil {
		return err
	}

	_, err = table(ctx).WhereEq("id", config.ID).Update(ctx, db.Values{
		"value":      toStored(value, config.Type),
		"updated_at": date.Now(ctx),
	})

	return err
}

// cachedOption is one option as the cache stores it, with its type so whole
// numbers can be restored after the cache's JSON round trip.
type cachedOption struct {
	Key   string `json:"key"`
	Type  string `json:"type"`
	Value any    `json:"value"`
}

// build returns the configuration as a key and value map, cached until an
// option changes. Secrets are left out unless loadSecret is true, which also
// skips the cache.
func build(ctx context.Context, loadSecret bool) (map[string]any, error) {
	if loadSecret || From(ctx).cfg.DisableCache {
		options, err := buildConfig(ctx, loadSecret)

		return toMap(options), err
	}

	options, err := cache.Remember(ctx, CacheKey, cacheFor, func(ctx context.Context) ([]cachedOption, error) {
		return buildConfig(ctx, false)
	})

	return toMap(options), err
}

// toMap turns the options into a key and value map.
func toMap(options []cachedOption) map[string]any {
	config := make(map[string]any, len(options))

	for _, option := range options {
		value := option.Value
		if number, ok := value.(float64); ok && isWholeNumberType(option.Type) {
			value = int64(number)
		}

		config[option.Key] = value
	}

	return config
}

func isWholeNumberType(kind string) bool {
	switch strings.ToLower(kind) {
	case "number", "integer", "int":
		return true
	}

	return false
}

// buildConfig reads the configuration from the database, a page of rows at a time.
func buildConfig(ctx context.Context, loadSecret bool) ([]cachedOption, error) {
	query := table(ctx)
	if !loadSecret {
		query = query.WhereEq("secret", false)
	}

	var options []cachedOption

	for rows, err := range query.ChunkByID[Configuration](ctx, chunkSize, "id") {
		if err != nil {
			return nil, err
		}

		for _, row := range rows {
			value, err := row.CastValue(ctx)
			if err != nil {
				return nil, fmt.Errorf("dbconfig: reading %s: %w", row.Key, err)
			}

			options = append(options, cachedOption{Key: row.Key, Type: row.Type, Value: value})
		}
	}

	return options, nil
}

// forgetCache clears the cached configuration.
func forgetCache(ctx context.Context) error {
	return cache.Forget(ctx, CacheKey)
}
