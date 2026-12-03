package dbconfig_test

import (
	"errors"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/toneflix/laravel-dbconfig-go"
	fileable "github.com/toneflix/laravel-fileable-go"
	laravel "go.laravel.com"
	"go.laravel.com/cache"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/db/sqlite"
	"go.laravel.com/laraveltest"
	"go.laravel.com/routing"
	"go.laravel.com/validation"
	"go.laravel.com/validation/rule"
	"go.laravel.com/web"
	"go.laravel.com/webtest"
)

type uploadForm struct {
	Key   string        `json:"key"`
	Files []*web.Upload `json:"files"`
}

func (f *uploadForm) Rules() validation.Rules {
	return validation.For(f, rule.Field(&f.Files, rule.Required))
}

func upload(r *web.Request) *web.Response {
	form, err := r.Validate[uploadForm]()
	if err != nil {
		return web.Fail(err)
	}

	config, err := dbconfig.SetFiles(r, form.Key, form.Files...)
	if err != nil {
		return web.Fail(err)
	}

	return web.JSON(config)
}

func newApp(t testing.TB, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	return newAppWith(t, dbconfig.New(), with...)
}

func newAppWith(t testing.TB, pkg *dbconfig.DbConfig, with ...laraveltest.Option) *laraveltest.Client {
	t.Helper()

	with = append([]laraveltest.Option{
		laraveltest.Env(map[string]string{"DATABASE_URL": "sqlite::memory:"}),
		laraveltest.RefreshDatabase,
		laraveltest.FakeDisk("public"),
	}, with...)

	return laraveltest.New(t, laravel.Options{
		Drivers:  []db.Driver{sqlite.Driver},
		Packages: []laravel.Package{fileable.New(), pkg},
		Routes: laravel.Routes{
			Web: func(route *routing.Router, _ *config.Config) {
				route.Post("/upload", upload)
			},
		},
	}, with...)
}

func createFoo(t *testing.T, client *laraveltest.Client) {
	t.Helper()

	client.Command(`dbconfig:create foo "Foo" bar string -f`).AssertSuccessful()
}

func assertValue(t *testing.T, client *laraveltest.Client, key string, want any) {
	t.Helper()

	got, ok, err := dbconfig.Get(client.Context(), key)
	if err != nil {
		t.Fatal(err)
	}

	if want == nil {
		if ok {
			t.Fatalf("expected %s to be missing, got %#v", key, got)
		}

		return
	}

	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("expected %s to be %#v, got %#v", key, want, got)
	}
}

func TestThePackageReadsTheConfigurationFromTheEnvironment(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"DBCONFIG_CONFIGURATIONS_TABLE": "settings"}))

	cfg := dbconfig.From(client.Context()).Config()
	if cfg.Tables.Configurations != "settings" || cfg.Tables.Fileables != "fileables" || cfg.UploadCollection.Path != "storage/" || cfg.DisableCache {
		t.Fatalf("unexpected config %+v", cfg)
	}

	client.AssertDatabaseCount("settings", 0)
}

func TestCanGetConfigValue(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	assertValue(t, client, "foo", "bar")

	fallback, err := dbconfig.GetOr(client.Context(), "missing", "fallback")
	if err != nil || fallback != "fallback" {
		t.Fatalf("expected the fallback, got %v, %v", fallback, err)
	}
}

func TestCanSetConfigValue(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	if _, err := dbconfig.Set(client.Context(), map[string]any{"foo": "baz"}); err != nil {
		t.Fatal(err)
	}

	assertValue(t, client, "foo", "baz")
}

func TestSettingAnUnknownOptionFails(t *testing.T) {
	client := newApp(t)

	_, err := dbconfig.Set(client.Context(), map[string]any{"nope": "baz"})
	if !errors.Is(err, dbconfig.ErrNotFound) || err.Error() != "nope is not a valid configuration option" {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestCanGetAllConfigAsAMap(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	config, err := dbconfig.All(client.Context())
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := config["foo"]; !ok {
		t.Fatalf("expected foo in %v", config)
	}
}

func TestCanSetBooleanAsAConfigValue(t *testing.T) {
	client := newApp(t)
	client.Command(`dbconfig:create boo "Boo" 1 bool -f`).AssertSuccessful()

	assertValue(t, client, "boo", true)

	if _, err := dbconfig.Set(client.Context(), map[string]any{"boo": false}); err != nil {
		t.Fatal(err)
	}

	assertValue(t, client, "boo", false)
}

func TestValuesAreCastByType(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	options := []dbconfig.Option{dbconfig.NewOption("limit", "Limit"), dbconfig.NewOption("rate", "Rate"), dbconfig.NewOption("mail", "Mail")}
	options[0].Type, options[0].Value = "integer", "12"
	options[1].Type, options[1].Value = "float", 1.5
	options[2].Type, options[2].Value = "json", map[string]any{"from": "a@b.c"}

	for _, option := range options {
		if err := option.Save(ctx); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := dbconfig.All(ctx); err != nil {
		t.Fatal(err)
	}

	config, err := dbconfig.All(ctx)
	if err != nil {
		t.Fatal(err)
	}

	if limit, rate := config["limit"], config["rate"]; limit != int64(12) || rate != 1.5 {
		t.Fatalf("unexpected values %#v and %#v", limit, rate)
	}

	assertValue(t, client, "mail.from", "a@b.c")
}

func TestSecretsAreLeftOutUnlessAskedFor(t *testing.T) {
	client := newApp(t)
	ctx := client.Context()

	option := dbconfig.NewOption("api_key", "API Key")
	option.Value, option.Secret = "secret", true
	if err := option.Save(ctx); err != nil {
		t.Fatal(err)
	}

	assertValue(t, client, "api_key", nil)

	if _, err := dbconfig.Set(ctx, map[string]any{"api_key": dbconfig.SecretMask}); err != nil {
		t.Fatal(err)
	}

	config, err := dbconfig.AllWithSecrets(ctx)
	if err != nil || config["api_key"] != "secret" {
		t.Fatalf("expected the secret, got %v, %v", config, err)
	}
}

func TestConfigsCanBeCached(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	if _, err := dbconfig.All(client.Context()); err != nil {
		t.Fatal(err)
	}

	cached, ok, err := cache.Get[[]map[string]any](client.Context(), dbconfig.CacheKey)
	if err != nil || !ok || len(cached) != 1 || cached[0]["value"] != "bar" {
		t.Fatalf("expected the cached configuration, got %v, %v, %v", cached, ok, err)
	}
}

func TestConfigsCanBeNonCached(t *testing.T) {
	client := newApp(t, laraveltest.Env(map[string]string{"DBCONFIG_DISABLE_CACHE": "true"}))
	createFoo(t, client)

	if _, err := dbconfig.All(client.Context()); err != nil {
		t.Fatal(err)
	}

	if _, ok, _ := cache.Get[[]map[string]any](client.Context(), dbconfig.CacheKey); ok {
		t.Fatal("expected nothing cached")
	}
}

func TestCanSetConfigOptionWithArtisan(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	client.Command("dbconfig:set",
		laraveltest.Answer("What do you want to configure?", "foo"),
		laraveltest.Answer("What do you want to set as the value for foo?", "baz"),
	).AssertSuccessful().AssertErrorOutputContains("New configuration value for `foo` is baz.")
}

func TestSettingAnInvalidValueWithArtisanFails(t *testing.T) {
	client := newApp(t)
	client.Command(`dbconfig:create limit "Limit" 1 integer -f`).AssertSuccessful()

	client.Command("dbconfig:set limit abc").
		AssertExitCode(1).
		AssertErrorOutputContains("abc is not a valid integer value for limit")
}

func TestCanCreateConfigOptionWithArtisan(t *testing.T) {
	client := newApp(t)

	client.Command("dbconfig:create",
		laraveltest.Answer("What type of value should this config expect?", "string"),
		laraveltest.Answer("What should be the key for this config (snake_cased or whatever you like)?", "foo"),
		laraveltest.Answer("What should be the title for this config?", "Foo"),
		laraveltest.Answer("What should be the default value for this config?", "bar"),
		laraveltest.Answer("Add an optional hint?", "This is a hint"),
		laraveltest.Answer("Are you sure you want to continue creating the foo config option?", "yes"),
	).AssertSuccessful()

	assertValue(t, client, "foo", "bar")
}

func TestCanShowDefaultTypeListIfUserEntersANonSupportedType(t *testing.T) {
	client := newApp(t)

	client.Command(`dbconfig:create foo "Foo" bar stringr`,
		laraveltest.Answer("The type you provided `stringr` is not supported, choose from the list.", "string"),
		laraveltest.Answer("Add an optional hint?", "This is a fix"),
		laraveltest.Answer("Are you sure you want to continue creating the foo config option?", "yes"),
	).AssertSuccessful()
}

func TestWillAskForANewKeyIfProvidedKeyIsTaken(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	client.Command("dbconfig:create",
		laraveltest.Answer("What type of value should this config expect?", "string"),
		laraveltest.Answer("What should be the key for this config (snake_cased or whatever you like)?", "foo"),
		laraveltest.Answer("This configuration key already exists and cannot be used, please enter another key.", "foobar"),
		laraveltest.Answer("What should be the title for this config?", "Foo"),
		laraveltest.Answer("What should be the default value for this config?", "bar"),
		laraveltest.Answer("Add an optional hint?", "This is a hint"),
		laraveltest.Answer("Are you sure you want to continue creating the foobar config option?", "yes"),
	).AssertSuccessful()
}

func TestCanDeleteAConfigOptionWithArtisan(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	client.Command("dbconfig:purge foo",
		laraveltest.Answer("Are you sure you want to delete the `foo` config option?", "yes"),
	).AssertSuccessful()

	assertValue(t, client, "foo", nil)
}

func TestCanCancelDeletingAConfigOptionWithArtisan(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	client.Command("dbconfig:purge foo",
		laraveltest.Answer("Are you sure you want to delete the `foo` config option?", "no"),
	).AssertSuccessful()

	assertValue(t, client, "foo", "bar")
}

func TestCanPurgeConfigurationTableWithArtisan(t *testing.T) {
	client := newApp(t)
	createFoo(t, client)

	client.Command("dbconfig:purge",
		laraveltest.Answer("You have not provided any configuration option key, do you want to purge the entire `configurations` table?", "yes"),
	).AssertSuccessful()

	config, err := dbconfig.All(client.Context())
	if err != nil || len(config) != 0 {
		t.Fatalf("expected no options, got %v, %v", config, err)
	}
}

func TestCanShowTheConfigurationWithArtisan(t *testing.T) {
	client := newApp(t)

	option := dbconfig.NewOption("mail", "Mail")
	option.Type, option.Value = "json", map[string]any{"from": "a@b.c"}
	if err := option.Save(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.Command("dbconfig:show").
		AssertSuccessful().
		AssertOutputContains("mail.from").
		AssertOutputContains("a@b.c")
}

func TestSyncWritesTheListedOptions(t *testing.T) {
	option := dbconfig.NewOption("app_name", "App Name")
	option.Value = "Toneflix"
	client := newAppWith(t, dbconfig.New(func(cfg *dbconfig.Config) { cfg.Options = []dbconfig.Option{option} }))

	client.Command("dbconfig:sync").AssertSuccessful().AssertErrorOutputContains("Syncing Complete.")

	assertValue(t, client, "app_name", "Toneflix")
}

func TestSyncReportsMissingOptions(t *testing.T) {
	client := newApp(t)

	client.Command("dbconfig:sync").AssertExitCode(1)
}

func TestCanSetFileAsAConfigValue(t *testing.T) {
	client := newApp(t)

	option := dbconfig.NewOption("app_logo", "App Logo")
	option.Type = "file"
	if err := option.Save(client.Context()); err != nil {
		t.Fatal(err)
	}

	if logo, _, _ := dbconfig.Get(client.Context(), "app_logo"); !strings.HasSuffix(logo.(string), "default.png") {
		t.Fatalf("expected the default media, got %v", logo)
	}

	client.Upload("/upload", url.Values{"key": {"app_logo"}}, webtest.FakeImage("files", "avatar.png", 10, 10)).AssertOK()

	logo, _, err := dbconfig.Get(client.Context(), "app_logo")
	if err != nil || !strings.HasSuffix(logo.(string), ".png") || !strings.Contains(logo.(string), "/storage/") {
		t.Fatalf("expected the logo URL, got %v, %v", logo, err)
	}
}

func TestCanSetSeveralFilesAsAConfigValue(t *testing.T) {
	client := newApp(t)

	option := dbconfig.NewOption("gallery", "Gallery")
	option.Type = "files"
	if err := option.Save(client.Context()); err != nil {
		t.Fatal(err)
	}

	client.Upload("/upload", url.Values{"key": {"gallery"}},
		webtest.FakeImage("files", "one.png", 10, 10),
		webtest.FakeImage("files", "two.png", 10, 10),
	).AssertOK()

	gallery, _, err := dbconfig.Get(client.Context(), "gallery")
	if urls, ok := gallery.([]any); err != nil || !ok || len(urls) != 2 {
		t.Fatalf("expected two URLs, got %#v, %v", gallery, err)
	}
}
