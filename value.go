package dbconfig

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// SecretMask is shown in place of a secret, and setting a secret to it leaves
// the stored value unchanged.
const SecretMask = "***********"

// ValidTypes are the configuration types that dbconfig:create accepts.
var ValidTypes = []string{"textarea", "string", "file", "files", "json", "bool", "text", "number", "integer", "float", "int"}

// IsTruthy reports whether a value counts as true, following PHP's
// FILTER_VALIDATE_BOOLEAN.
func IsTruthy(value any) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "1", "true", "on", "yes":
			return true
		}
	case int:
		return v == 1
	case int64:
		return v == 1
	case float64:
		return v == 1
	}

	return false
}

// toStored converts a value into the text stored in the value column for an
// option of type kind. A nil result stores NULL.
func toStored(value any, kind string) *string {
	kind = strings.ToLower(kind)

	text := func(s string) *string { return &s }

	switch v := value.(type) {
	case nil:
		return nil
	case map[string]any, []any:
		encoded, _ := json.Marshal(v)

		return text(string(encoded))
	}

	switch {
	case kind == "float":
		return text(strconv.FormatFloat(asFloat(value), 'f', -1, 64))
	case kind == "number" || kind == "integer":
		return text(strconv.FormatInt(asInt(value), 10))
	}

	switch v := value.(type) {
	case bool:
		if v {
			return text("1")
		}

		return text("0")
	case string:
		if IsTruthy(v) {
			return text("1")
		}

		return text(v)
	}

	if IsTruthy(value) {
		return text("1")
	}

	encoded, _ := json.Marshal(value)

	return text(string(encoded))
}

// fromStored converts a stored value column into the value returned for an
// option of type kind. File options are resolved separately.
func fromStored(value *string, kind string) any {
	switch strings.ToLower(kind) {
	case "bool", "boolean":
		return value != nil && IsTruthy(*value)
	case "json", "array":
		var decoded any
		if value == nil || json.Unmarshal([]byte(*value), &decoded) != nil || decoded == nil {
			return map[string]any{}
		}

		return decoded
	case "number", "integer", "int":
		if value == nil {
			return int64(0)
		}

		return asInt(*value)
	case "float":
		if value == nil {
			return float64(0)
		}

		return asFloat(*value)
	}

	if value == nil {
		return nil
	}

	return *value
}

// asInt reads a value as a whole number, the way PHP's (int) cast does.
func asInt(value any) int64 {
	return int64(math.Trunc(asFloat(value)))
}

// asFloat reads a value as a float, the way PHP's (float) cast does, taking
// the leading number of a string.
func asFloat(value any) float64 {
	switch v := value.(type) {
	case bool:
		if v {
			return 1
		}
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case float64:
		return v
	case string:
		return leadingNumber(strings.TrimSpace(v))
	}

	return 0
}

func leadingNumber(text string) float64 {
	end := 0
	for i, char := range text {
		if (char >= '0' && char <= '9') || char == '.' || (i == 0 && (char == '-' || char == '+')) {
			end = i + 1

			continue
		}

		break
	}

	number, _ := strconv.ParseFloat(text[:end], 64)

	return number
}

// dotGet looks up a dot-separated key, such as mail.from, the way PHP's
// Arr::get does.
func dotGet(config map[string]any, key string) (any, bool) {
	if value, ok := config[key]; ok {
		return value, true
	}

	segments := strings.Split(key, ".")
	current, ok := config[segments[0]]
	if !ok {
		return nil, false
	}

	for _, segment := range segments[1:] {
		switch v := current.(type) {
		case map[string]any:
			if current, ok = v[segment]; !ok {
				return nil, false
			}
		case []any:
			index, err := strconv.Atoi(segment)
			if err != nil || index < 0 || index >= len(v) {
				return nil, false
			}

			current = v[index]
		default:
			return nil, false
		}
	}

	return current, true
}
