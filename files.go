package dbconfig

import (
	"context"
	"encoding/json"

	fileable "github.com/toneflix/laravel-fileable-go"
	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/web"
)

// Collection is the laravel-fileable collection that configuration files are stored in.
const Collection = "dbconfig"

// MorphType is the fileable_type of a configuration's rows in the fileables table.
const MorphType = "configuration"

// fileChunkSize is how many file rows are read per query.
const fileChunkSize = 100

// File is a row of the fileables table.
type File struct {
	ID   int64  `json:"id"`
	File string `json:"file"`
}

// media returns laravel-fileable's service with the dbconfig collection added.
func media(ctx context.Context) *fileable.Media {
	m := fileable.From(ctx)

	if _, ok := m.Collection(Collection); !ok {
		upload := From(ctx).cfg.UploadCollection
		m.AddCollection(Collection, fileable.Collection{Path: upload.Path, Default: upload.Default})
	}

	return m
}

// filesOf returns the files stored for an option, oldest first.
func filesOf(ctx context.Context, c Configuration) ([]File, error) {
	query := db.Table(From(ctx).cfg.Tables.Fileables).
		Select("id", "file").
		WhereEq("fileable_type", MorphType).
		WhereEq("fileable_id", c.ID)

	var files []File
	for page, err := range query.ChunkByID[File](ctx, fileChunkSize, "id") {
		if err != nil {
			return nil, err
		}

		files = append(files, page...)
	}

	return files, nil
}

// resolveFiles returns the URL of a file option, or the URLs of a files
// option. A file option without a file returns the default media of the
// default collection.
func resolveFiles(ctx context.Context, c Configuration) (any, error) {
	m := media(ctx)

	files, err := filesOf(ctx, c)
	if err != nil {
		return nil, err
	}

	urls := make([]any, 0, len(files))
	for _, file := range files {
		url, err := m.GetMedia(ctx, Collection, file.File)
		if err != nil {
			return nil, err
		}

		urls = append(urls, url)
	}

	if c.Type == "files" {
		return urls, nil
	}

	if len(urls) > 0 {
		return urls[0], nil
	}

	return m.DefaultMedia(ctx, "default")
}

// upload stores files for an option, replacing its earlier files in order,
// and returns the JSON list of file row IDs that becomes the option's value.
func upload(ctx context.Context, c Configuration, uploads []*web.Upload) (string, error) {
	m := media(ctx)
	fileables := db.Table(From(ctx).cfg.Tables.Fileables)

	existing, err := filesOf(ctx, c)
	if err != nil {
		return "", err
	}

	meta, err := json.Marshal(map[string]string{"type": "configuration", "key": c.Key})
	if err != nil {
		return "", err
	}

	ids := make([]int64, 0, len(uploads))
	for index, file := range uploads {
		old := ""
		if index < len(existing) {
			old = existing[index].File
		}

		saved, err := m.Save(ctx, Collection, file, old)
		if err != nil {
			return "", err
		}

		now := date.Now(ctx)
		if index < len(existing) {
			id := existing[index].ID
			_, err = fileables.WhereEq("id", id).Update(ctx, db.Values{"file": saved.NewName, "meta": string(meta), "updated_at": now})
			ids = append(ids, id)
		} else {
			var id int64
			id, err = fileables.InsertGetID(ctx, db.Values{
				"fileable_type":       MorphType,
				"fileable_id":         c.ID,
				"file":                saved.NewName,
				"fileable_collection": Collection,
				"meta":                string(meta),
				"created_at":          now,
				"updated_at":          now,
			})
			ids = append(ids, id)
		}

		if err != nil {
			return "", err
		}
	}

	encoded, err := json.Marshal(ids)

	return string(encoded), err
}

// SetFiles stores uploaded files as the value of a file or files option,
// replacing its earlier files in order, and returns the rebuilt configuration.
// It returns an error matching [ErrNotFound] when the option doesn't exist.
func SetFiles(ctx context.Context, key string, uploads ...*web.Upload) (map[string]any, error) {
	config, err := Find(ctx, key)
	if err != nil {
		return nil, err
	}

	stored, err := upload(ctx, config, uploads)
	if err != nil {
		return nil, err
	}

	_, err = table(ctx).WhereEq("id", config.ID).Update(ctx, db.Values{"value": stored, "updated_at": date.Now(ctx)})
	if err != nil {
		return nil, err
	}

	if err := forgetCache(ctx); err != nil {
		return nil, err
	}

	return build(ctx, false)
}
