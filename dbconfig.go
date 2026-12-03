// Package dbconfig is a Laravel Go package that configures your application
// with database entries, with support for arrays and files.
//
// It is the Go port of the toneflix/laravel-dbconfig PHP package. Install it
// with [New] in laravel.Options.Packages, run your migrations, then read and
// write options with the package functions:
//
//	_, err := dbconfig.Set(ctx, map[string]any{"app_name": "Toneflix"})
//	name, ok, err := dbconfig.Get(ctx, "app_name")
package dbconfig

import (
	"context"

	laravel "go.laravel.com"
)

// Config is the package's settings, the counterpart of PHP's
// config/laravel-dbconfig.php.
type Config struct {
	// UploadCollection is where uploaded configuration files are stored.
	UploadCollection UploadCollection
	// Tables names the tables the package uses. Set them before migrating.
	Tables Tables
	// DisableCache reads the configuration table on every call instead of
	// caching it. DBCONFIG_DISABLE_CACHE sets it.
	DisableCache bool
	// Options are the options that dbconfig:sync and the dbconfig:options
	// seeder write, the counterpart of PHP's ConfigurationSeeder.
	Options []Option
}

// UploadCollection is the laravel-fileable collection for uploaded files.
type UploadCollection struct {
	// Path is the folder files are stored in. DBCONFIG_UPLOAD_PATH sets it.
	Path string
	// Default is the file shown when an option has none. DBCONFIG_UPLOAD_DEFAULT sets it.
	Default string
}

// Tables are the table names the package uses.
type Tables struct {
	// Configurations holds the options. DBCONFIG_CONFIGURATIONS_TABLE sets it.
	Configurations string
	// Fileables holds the options' files. DBCONFIG_FILEABLES_TABLE sets it.
	Fileables string
}

// DbConfig is the package and its service. Install it with
// laravel.Options.Packages.
type DbConfig struct {
	configure []func(cfg *Config)
	cfg       Config
}

// New returns the package. Each configure function changes the settings that
// the package read from the environment.
func New(configure ...func(cfg *Config)) *DbConfig {
	return &DbConfig{configure: configure}
}

// Register installs the package in an application.
func (d *DbConfig) Register(app *laravel.Registrar) error {
	env := app.Env()
	d.cfg = Config{
		UploadCollection: UploadCollection{
			Path:    env.String("DBCONFIG_UPLOAD_PATH", "storage/"),
			Default: env.String("DBCONFIG_UPLOAD_DEFAULT", "default.png"),
		},
		Tables: Tables{
			Configurations: env.String("DBCONFIG_CONFIGURATIONS_TABLE", "configurations"),
			Fileables:      env.String("DBCONFIG_FILEABLES_TABLE", "fileables"),
		},
		DisableCache: env.Bool("DBCONFIG_DISABLE_CACHE", false),
	}

	for _, change := range d.configure {
		change(&d.cfg)
	}

	app.Services(d)
	app.Migrations(d.migrations()...)
	app.Seeders(laravel.Seeder{Name: "dbconfig:options", Run: d.sync})
	app.Commands(&createCommand{}, &setCommand{}, &showCommand{}, &purgeCommand{}, &syncCommand{})

	return nil
}

// From returns the package that ctx's application installed. It panics when
// the application didn't install the package.
func From(ctx context.Context) *DbConfig {
	return laravel.ServicesOf[*DbConfig](ctx)
}

// Config returns the package's settings.
func (d *DbConfig) Config() Config {
	return d.cfg
}

// sync writes the options listed in Config.Options.
func (d *DbConfig) sync(ctx context.Context) error {
	for _, option := range d.cfg.Options {
		if err := option.Save(ctx); err != nil {
			return err
		}
	}

	return nil
}
