package dbconfig

import "context"

// Get returns the value of key, which may reach into a JSON value with dots
// (mail.from). It reports false when the option is missing or null.
func Get(ctx context.Context, key string) (any, bool, error) {
	config, err := build(ctx, false)
	if err != nil {
		return nil, false, err
	}

	value, ok := dotGet(config, key)

	return value, ok && value != nil, nil
}

// GetOr returns the value of key, or fallback when it is missing or null.
func GetOr(ctx context.Context, key string, fallback any) (any, error) {
	value, ok, err := Get(ctx, key)
	if err != nil || !ok {
		return fallback, err
	}

	return value, nil
}

// All returns every option except secrets, as a key and value map.
func All(ctx context.Context) (map[string]any, error) {
	return build(ctx, false)
}

// AllWithSecrets returns every option including secrets, read without the cache.
func AllWithSecrets(ctx context.Context) (map[string]any, error) {
	return build(ctx, true)
}

// Set stores the values of several options and returns the rebuilt
// configuration. It returns an error matching [ErrNotFound] when an option
// doesn't exist.
func Set(ctx context.Context, values map[string]any) (map[string]any, error) {
	return setConfig(ctx, values, false)
}
