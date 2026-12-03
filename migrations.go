package dbconfig

import (
	"context"

	"go.laravel.com/db"
	"go.laravel.com/schema"
)

// migrations returns the package's migrations, using the configured table names.
func (d *DbConfig) migrations() []db.Migration {
	return []db.Migration{
		{Name: "2022_06_30_045718_create_fileables_table", Run: d.createFileablesTable},
		{Name: "2022_11_01_225856_create_configurations_table", Run: d.createConfigurationsTable},
	}
}

func (d *DbConfig) createFileablesTable(ctx context.Context) error {
	return schema.Create(ctx, d.cfg.Tables.Fileables, func(table *schema.Blueprint) {
		table.ID()
		table.NullableMorphs("fileable")
		table.Text("description").Nullable()
		table.String("model").Nullable()
		table.String("file")
		table.String("fileable_collection").Nullable()
		table.JSON("meta").Nullable()
		table.Timestamps()
	})
}

func (d *DbConfig) createConfigurationsTable(ctx context.Context) error {
	return schema.Create(ctx, d.cfg.Tables.Configurations, func(table *schema.Blueprint) {
		table.ID()
		table.String("key").Unique()
		table.String("title").Nullable()
		table.String("type").Default("string")
		table.String("group").Default("main")
		table.Text("value").Nullable()
		table.Integer("count").Nullable()
		table.Integer("max").Nullable()
		table.Integer("col").Nullable().Default(12)
		table.String("hint").Nullable()
		table.Boolean("autogrow").Default(false)
		table.Boolean("secret").Default(false)
		table.JSON("choices").Nullable()
		table.Timestamps()
	})
}
