package dbconfig

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	laravel "go.laravel.com"
	"go.laravel.com/console"
	"go.laravel.com/db"
)

// arg returns the command's nth argument, or "" when it wasn't given.
func arg(c *console.Console, n int) string {
	if n < len(c.Args) {
		return c.Args[n]
	}

	return ""
}

// createCommand creates a new configuration option.
type createCommand struct {
	group  string
	secret bool
	force  bool
	cols   int64
	max    int64
}

func (*createCommand) Name() string        { return "dbconfig:create" }
func (*createCommand) Description() string { return "Creates a new configuration option." }

func (*createCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "key", Description: "The key of the config option to create."},
		{Name: "title", Description: "The title of the config option to create."},
		{Name: "value", Description: "The default value for the config option"},
		{Name: "type", Description: "The expected type of the config option"},
		{Name: "hint", Description: "Add a hint for the config option"},
		{Name: "choices", Description: "If the config option expect predefined values, provide those options here", Many: true},
	}
}

func (cmd *createCommand) Flags(flags *flag.FlagSet) {
	for _, name := range []string{"group", "g"} {
		flags.StringVar(&cmd.group, name, "main", "Set the default group for the config option")
	}
	for _, name := range []string{"secret", "s"} {
		flags.BoolVar(&cmd.secret, name, false, "Determines if the config option is a secret")
	}
	for _, name := range []string{"force", "f"} {
		flags.BoolVar(&cmd.force, name, false, "No confirmation will be required.")
	}
	for _, name := range []string{"cols", "c"} {
		flags.Int64Var(&cmd.cols, name, 6, "The number of columns this config option is to take (when looping in the UI)")
	}
	for _, name := range []string{"max", "m"} {
		flags.Int64Var(&cmd.max, name, 0, "If the config option is of type int,float,number,integer, set a max value")
	}
}

func (cmd *createCommand) Run(ctx context.Context, c *console.Console) error {
	kind, err := cmd.configType(ctx, c, arg(c, 3))
	if err != nil {
		return err
	}

	key, err := cmd.configKey(ctx, c, arg(c, 0))
	if err != nil {
		return err
	}

	title := arg(c, 1)
	if title == "" {
		if title, err = c.Ask(ctx, "What should be the title for this config?"); err != nil {
			return err
		}
	}

	var value any
	switch kind {
	case "json":
		value = "{}"
	case "file", "files":
	default:
		text := arg(c, 2)
		if text == "" {
			if text, err = c.Ask(ctx, "What should be the default value for this config?"); err != nil {
				return err
			}
		}

		value = castDefault(kind, text)
	}

	hint := arg(c, 4)
	if hint == "" && !cmd.force {
		if hint, err = c.Ask(ctx, "Add an optional hint?"); err != nil {
			return err
		}
	}

	if key == "" || title == "" {
		c.Error(ErrInvalid.Error())

		return console.Exit(1)
	}

	if !cmd.force {
		question := fmt.Sprintf("Are you sure you want to continue creating the %s config option?", key)
		if confirmed, err := c.Confirm(ctx, question, false); err != nil || !confirmed {
			return err
		}
	}

	option := NewOption(key, title)
	option.Type = kind
	option.Value = value
	option.Hint = hint
	option.Group = cmd.group
	option.Secret = cmd.secret
	option.Col = &cmd.cols
	if cmd.max != 0 {
		option.Max = &cmd.max
	}
	for _, choice := range c.Args[min(len(c.Args), 5):] {
		option.Choices = append(option.Choices, choice)
	}

	if err := option.Save(ctx); err != nil {
		return err
	}

	c.Infof("Your configuration option \"%s\" has been created successfully.", key)

	return nil
}

// configType returns the given type, or the type picked from the list when
// none or an unsupported one is given.
func (*createCommand) configType(ctx context.Context, c *console.Console, given string) (string, error) {
	question := "What type of value should this config expect?"

	switch {
	case slices.Contains(ValidTypes, given):
		return given, nil
	case given != "":
		question = fmt.Sprintf("The type you provided `%s` is not supported, choose from the list.", given)
	}

	return c.Choice(ctx, question, ValidTypes)
}

// configKey returns the given key, asking again while it is missing or taken.
func (*createCommand) configKey(ctx context.Context, c *console.Console, key string) (string, error) {
	var err error
	if key == "" {
		if key, err = c.Ask(ctx, "What should be the key for this config (snake_cased or whatever you like)?"); err != nil {
			return "", err
		}
	}

	for {
		exists, err := Exists(ctx, key)
		if err != nil || !exists {
			return key, err
		}

		if key, err = c.Ask(ctx, "This configuration key already exists and cannot be used, please enter another key."); err != nil {
			return "", err
		}
	}
}

func castDefault(kind, value string) any {
	switch kind {
	case "bool":
		return IsTruthy(value)
	case "number", "integer":
		return asInt(value)
	case "float":
		return asFloat(value)
	}

	return value
}

// setCommand sets the value of a configuration.
type setCommand struct{}

func (*setCommand) Name() string        { return "dbconfig:set" }
func (*setCommand) Description() string { return "Set the value of a configuration" }

func (*setCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "option", Description: "The key of the config option to set (you can leave empty to pick from a list)."},
		{Name: "value", Description: "The new value for the config option"},
	}
}

func (*setCommand) Run(ctx context.Context, c *console.Console) error {
	option, err := arg(c, 0), error(nil)
	if option == "" {
		config, err := All(ctx)
		if err != nil {
			return err
		}

		keys := make([]string, 0, len(config))
		for key := range config {
			keys = append(keys, key)
		}
		sort.Strings(keys)

		if option, err = c.Choice(ctx, "What do you want to configure?", keys); err != nil {
			return err
		}
	}

	value := arg(c, 1)
	if len(c.Args) < 2 {
		if value, err = c.Ask(ctx, fmt.Sprintf("What do you want to set as the value for %s?", option)); err != nil {
			return err
		}
	}

	config, err := Find(ctx, option)
	if errors.Is(err, ErrNotFound) {
		c.Errorf("%s is not a valid configuration option", option)

		return console.Exit(1)
	} else if err != nil {
		return err
	}

	parsed, ok := parseValue(config.Type, value)
	if !ok {
		kind := config.Type
		if kind == "array" {
			kind = "json"
		}
		c.Errorf("%s is not a valid %s value for %s", value, kind, option)

		return console.Exit(1)
	}

	if _, err := Set(ctx, map[string]any{option: parsed}); err != nil {
		return err
	}

	stored, _, err := Get(ctx, option)
	if err != nil {
		return err
	}

	shown, isText := stored.(string)
	if !isText {
		encoded, _ := json.Marshal(stored)
		shown = string(encoded)
	}

	c.Infof("New configuration value for `%s` is %s.", option, shown)

	return nil
}

// parseValue parses value for the option's type, reporting false when it
// isn't valid for that type.
func parseValue(kind, value string) (any, bool) {
	switch kind {
	case "json", "array":
		if !json.Valid([]byte(value)) {
			return nil, false
		}

		normalized := strings.NewReplacer(`"[`, "[", `]"`, "]", `"{`, "{", `}"`, "}", "'", `"`).Replace(value)

		var decoded any
		if json.Unmarshal([]byte(normalized), &decoded) != nil {
			return nil, false
		}

		return decoded, true
	case "string", "text", "textarea":
		return value, true
	case "bool", "boolean":
		switch value {
		case "1", "true":
			return true, true
		case "0", "false":
			return false, true
		}
	case "number", "integer", "int":
		number, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)

		return number, err == nil
	case "float":
		number, err := strconv.ParseFloat(strings.TrimSpace(value), 64)

		return number, err == nil
	}

	return nil, false
}

// showCommand displays every configuration value.
type showCommand struct{}

func (*showCommand) Name() string { return "dbconfig:show" }
func (*showCommand) Description() string {
	return "Display all of the values for the database configurations"
}

func (*showCommand) Run(ctx context.Context, c *console.Console) error {
	name := From(ctx).cfg.Tables.Configurations

	exists, err := db.From(ctx).Schema().HasTable(ctx, name)
	if err != nil {
		return err
	}

	if !exists {
		c.Errorf("The database configuration table `%s` does not exist.", name)

		return console.Exit(1)
	}

	config, err := AllWithSecrets(ctx)
	if err != nil {
		return err
	}

	var rows [][]string
	for key, value := range config {
		rows = flatten(key, value, rows)
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i][0] < rows[j][0] })

	c.Line(name)
	c.Table([]string{"Key", "Value"}, rows)

	return nil
}

// flatten turns nested JSON values into dot-separated keys, the way PHP's
// Arr::dot does.
func flatten(prefix string, value any, rows [][]string) [][]string {
	switch v := value.(type) {
	case map[string]any:
		if len(v) > 0 {
			for key, nested := range v {
				rows = flatten(prefix+"."+key, nested, rows)
			}

			return rows
		}
	case []any:
		if len(v) > 0 {
			for index, nested := range v {
				rows = flatten(prefix+"."+strconv.Itoa(index), nested, rows)
			}

			return rows
		}
	case string:
		return append(rows, []string{prefix, v})
	}

	encoded, _ := json.Marshal(value)

	return append(rows, []string{prefix, string(encoded)})
}

// purgeCommand removes one option, or every option.
type purgeCommand struct{}

func (*purgeCommand) Name() string { return "dbconfig:purge" }
func (*purgeCommand) Description() string {
	return "Purge or remove configuration options from the database"
}

func (*purgeCommand) Arguments() []laravel.Argument {
	return []laravel.Argument{
		{Name: "key", Description: "The key of a config option to delete (leave empty to purge the entire configuration table)."},
	}
}

func (*purgeCommand) Run(ctx context.Context, c *console.Console) error {
	key := arg(c, 0)
	name := From(ctx).cfg.Tables.Configurations

	message := fmt.Sprintf("You have not provided any configuration option key, do you want to purge the entire `%s` table?", name)
	if key != "" {
		message = fmt.Sprintf("Are you sure you want to delete the `%s` config option?", key)
	}

	confirmed, err := c.Confirm(ctx, message, false)
	if err != nil {
		return err
	}

	if !confirmed {
		c.Info("Action Cancelled.")

		return nil
	}

	if key != "" {
		exists, err := Exists(ctx, key)
		if err != nil {
			return err
		}

		if !exists {
			c.Errorf("The `%s` configuration option does not exist.", key)

			return console.Exit(1)
		}

		if _, err := table(ctx).WhereEq("key", key).Delete(ctx); err != nil {
			return err
		}

		c.Infof("The `%s` configuration option has been removed.", key)
	} else {
		if err := table(ctx).Truncate(ctx); err != nil {
			return err
		}

		c.Infof("The entire `%s` table has been purged, you now have a clean slate! Chiiii!!!", name)
	}

	return forgetCache(ctx)
}

// syncCommand writes the options listed in Config.Options.
type syncCommand struct{}

func (*syncCommand) Name() string { return "dbconfig:sync" }
func (*syncCommand) Description() string {
	return "Write the options listed in the package's Options setting to the database."
}

func (*syncCommand) Run(ctx context.Context, c *console.Console) error {
	options := From(ctx).cfg.Options
	if len(options) == 0 {
		c.Error("No configuration options are listed in the package's Options setting.")

		return console.Exit(1)
	}

	if err := From(ctx).sync(ctx); err != nil {
		return err
	}

	c.Success("Syncing Complete.")

	return nil
}
