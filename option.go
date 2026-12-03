package dbconfig

import (
	"context"
	"encoding/json"
	"errors"

	"go.laravel.com/date"
	"go.laravel.com/db"
)

// ErrInvalid is returned when an option's key or title is empty.
var ErrInvalid = errors.New("We could not save your config, please provide a valid key and title.")

// Option is a configuration option to create or replace, the counterpart of
// the attributes that dbconfig:create and PHP's seeder pass to
// Configuration::updateOrCreate. Start one with [NewOption].
type Option struct {
	Key      string
	Title    string
	Value    any
	Type     string
	Hint     string
	Group    string
	Secret   bool
	Col      *int64
	Max      *int64
	Count    *int64
	Autogrow bool
	Choices  []any
}

// NewOption starts an option of type string in the main group.
func NewOption(key, title string) Option {
	col := int64(12)

	return Option{Key: key, Title: title, Type: "string", Group: "main", Col: &col, Choices: []any{}}
}

// Save inserts the option, or replaces the option that has the same key.
func (o Option) Save(ctx context.Context) error {
	if o.Key == "" || o.Title == "" {
		return ErrInvalid
	}

	choices := o.Choices
	if choices == nil {
		choices = []any{}
	}

	encoded, err := json.Marshal(choices)
	if err != nil {
		return err
	}

	now := date.Now(ctx)
	values := db.Values{
		"title":      o.Title,
		"type":       o.Type,
		"group":      o.Group,
		"value":      toStored(o.Value, o.Type),
		"count":      o.Count,
		"max":        o.Max,
		"col":        o.Col,
		"hint":       o.Hint,
		"autogrow":   o.Autogrow,
		"secret":     o.Secret,
		"choices":    string(encoded),
		"updated_at": now,
	}

	exists, err := Exists(ctx, o.Key)
	if err != nil {
		return err
	}

	if exists {
		_, err = table(ctx).WhereEq("key", o.Key).Update(ctx, values)
	} else {
		values["key"] = o.Key
		values["created_at"] = now
		err = table(ctx).Insert(ctx, values)
	}

	if err != nil {
		return err
	}

	return forgetCache(ctx)
}
