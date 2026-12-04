# Laravel DbConfig for Go

A [Laravel Go](https://laravel.com/go) package that configures your application with database entries, with support for arrays and files. It's the Go port of [toneflix/laravel-dbconfig](https://github.com/toneflix/laravel-dbconfig), with the same tables, commands, value casting and cache.

## Requirements

- Go 1.27 or newer
- `go.laravel.com` v0.2 with a database driver
- [`laravel-fileable-go`](https://github.com/toneflix/laravel-fileable-go), which stores file options

## Installation

```shell
go get github.com/toneflix/laravel-dbconfig-go github.com/toneflix/laravel-fileable-go
```

Add both packages to `bootstrap/app.go`:

```go
import (
	dbconfig "github.com/toneflix/laravel-dbconfig-go"
	fileable "github.com/toneflix/laravel-fileable-go"
)

func Options() laravel.Options {
	return laravel.Options{
		Packages: []laravel.Package{fileable.New(), dbconfig.New()},
	}
}
```

The package's migrations run with your application's, so run them once:

```shell
laravel migrate
```

## Configuration

Set these in `.env`, or change `dbconfig.Config` in `dbconfig.New`. Set the table names before you migrate.

| Variable | Default | PHP config key |
| --- | --- | --- |
| `DBCONFIG_CONFIGURATIONS_TABLE` | `configurations` | `tables.configurations` |
| `DBCONFIG_FILEABLES_TABLE` | `fileables` | `tables.fileables` |
| `DBCONFIG_DISABLE_CACHE` | `false` | `disable_cache` |
| `DBCONFIG_UPLOAD_PATH` | `storage/` | `upload_collection.path` |
| `DBCONFIG_UPLOAD_DEFAULT` | `default.png` | `upload_collection.default` |

```go
dbconfig.New(func(cfg *dbconfig.Config) {
	cfg.DisableCache = true
})
```

## Usage

### Creating options

Create options from the command line with `dbconfig:create`, or in code with `Option`. Saving an option with an existing key replaces it, as PHP's `updateOrCreate` does:

```go
option := dbconfig.NewOption("app_name", "App Name")
option.Value = "Toneflix"
err := option.Save(ctx)
```

To seed many options, list them in `Config.Options`. `dbconfig:sync` writes them, and so does `db:seed`, through the package's `dbconfig:options` seeder:

```go
dbconfig.New(func(cfg *dbconfig.Config) {
	name := dbconfig.NewOption("app_name", "App Name")
	name.Value = "Toneflix"

	cfg.Options = []dbconfig.Option{name}
})
```

### Reading options

Values are `any`, cast by the option's type: `string`, `bool`, `int64`, `float64`, or a decoded JSON value. Dots reach into JSON values:

```go
name, ok, err := dbconfig.Get(ctx, "app_name")
from, ok, err := dbconfig.Get(ctx, "mail.from")
theme, err := dbconfig.GetOr(ctx, "theme", "light")
all, err := dbconfig.All(ctx)                 // every option except secrets
everything, err := dbconfig.AllWithSecrets(ctx)
```

### Updating options

```go
_, err := dbconfig.Set(ctx, map[string]any{"app_name": "Toneflix Code"})
```

Setting a secret to `dbconfig.SecretMask` (`***********`) keeps its stored value, so a form can send the mask back unchanged.

### Files

`file` and `files` options store uploads with laravel-fileable in the `dbconfig` collection. Reading them returns the file's URL, or a list of URLs:

```go
type logoForm struct {
	Logo *web.Upload `json:"logo"`
}

func (f *logoForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Logo, rule.Required))
}

func UpdateLogo(r *web.Request) *web.Response {
	form, err := r.Validate[logoForm]()
	if err != nil {
		return web.Fail(err)
	}

	if _, err := dbconfig.SetFiles(r, "app_logo", form.Logo); err != nil {
		return web.Fail(err)
	}

	return web.NoContent()
}
```

A `file` option without a file returns the default media of the `default` collection.

### PHP to Go

| PHP | Go |
| --- | --- |
| `dbconfig('key')`, `Configure::config('key')` | `dbconfig.Get(ctx, "key")` |
| `dbconfig('key', $default)` | `dbconfig.GetOr(ctx, "key", fallback)` |
| `dbconfig()` | `dbconfig.All(ctx)` |
| `dbconfig(loadSecret: true)` | `dbconfig.AllWithSecrets(ctx)` |
| `dbconfig(['key' => 'value'])` | `dbconfig.Set(ctx, map[string]any{"key": "value"})` |
| `dbconfig(['logo' => $file])` | `dbconfig.SetFiles(ctx, "logo", file)` |
| `Configuration::where('key', $key)->first()` | `dbconfig.Find(ctx, key)` |
| `Configuration::updateOrCreate(...)` | `dbconfig.NewOption(..).Save(ctx)` |
| `ConfigurationSeeder` | `Config.Options` with `dbconfig:sync` or `db:seed` |

## Commands

| Command | Does |
| --- | --- |
| `dbconfig:create [key] [title] [value] [type] [hint] [choices...] [-g group] [-s] [-f] [-c cols] [-m max]` | Creates an option, asking for anything missing |
| `dbconfig:set [option] [value]` | Sets an option's value, checked against its type |
| `dbconfig:show` | Shows every option, secrets included |
| `dbconfig:purge [key]` | Deletes an option, or every option |
| `dbconfig:sync` | Writes the options listed in `Config.Options` |

## Differences from the PHP package

- The `dbconfig()` helper takes one argument of several kinds in PHP. Go has a function for each use: `Get`, `GetOr`, `All`, `AllWithSecrets`, `Set` and `SetFiles`.
- There's nothing to publish. Configuration comes from `DBCONFIG_*` variables or `dbconfig.New`, and the migrations run with your application's. Go migrations only run forward, so there's no `down`.
- `dbconfig:sync` writes the options in `Config.Options` instead of running a seeder class, and the same options are the `dbconfig:options` seeder. The package ships no factory or seeder to publish.
- JSON lists are stored as lists. PHP's `JSON_FORCE_OBJECT` turned them into objects keyed `"0"`, `"1"` and so on.
- `float` options read back as floats. PHP cast them to whole numbers on read.
- `dbconfig:set` accepts `textarea` and `float` options, and `0` for whole-number options. PHP rejected those.
- A `files` upload replaces the option's earlier files in order. PHP reused the first file row for every upload.
- The value column is `text` instead of `string`, so long JSON values fit.
- HTTP request behaviour isn't ported: the `hide-secret` query flag and the type renames on `POST` and `PUT` requests. Mask secrets with `SecretMask` in your own response if you need to.
- Setting a missing option returns an error matching `ErrNotFound`. PHP failed with a null model error.
- The cache uses your default store under the same key, `laravel-dbconfig.configurations::build`, for ten years instead of forever, and is cleared on every write. It stores each option with its type, so whole numbers stay `int64` after a cache read.
- There's no `about` command entry.
- The configuration is read in pages of 500 rows, so a large table never loads at once.

## Testing

```shell
go test ./...
```

The tests use SQLite in memory and a fake public disk.

## License

MIT. See [LICENSE.md](LICENSE.md).
