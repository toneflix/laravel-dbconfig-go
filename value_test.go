package dbconfig

import (
	"reflect"
	"testing"
)

func TestValuesAreStoredAsPHPStoresThem(t *testing.T) {
	cases := []struct {
		value any
		kind  string
		want  string
	}{
		{"bar", "string", "bar"},
		{true, "bool", "1"},
		{"yes", "bool", "1"},
		{false, "bool", "0"},
		{"12.7", "integer", "12"},
		{"1.5", "float", "1.5"},
		{map[string]any{"a": 1}, "json", `{"a":1}`},
	}

	for _, c := range cases {
		if got := toStored(c.value, c.kind); got == nil || *got != c.want {
			t.Errorf("toStored(%#v, %s) = %v, want %s", c.value, c.kind, got, c.want)
		}
	}

	if got := toStored(nil, "string"); got != nil {
		t.Errorf("expected NULL, got %v", *got)
	}
}

func TestValuesAreReadBackByType(t *testing.T) {
	text := func(s string) *string { return &s }

	cases := []struct {
		value *string
		kind  string
		want  any
	}{
		{text("1"), "bool", true},
		{text("0"), "boolean", false},
		{text("42abc"), "int", int64(42)},
		{text("2.5"), "float", 2.5},
		{text(`{"a":1}`), "json", map[string]any{"a": float64(1)}},
		{nil, "json", map[string]any{}},
		{text("bar"), "string", "bar"},
		{nil, "string", nil},
	}

	for _, c := range cases {
		if got := fromStored(c.value, c.kind); !reflect.DeepEqual(got, c.want) {
			t.Errorf("fromStored(%v, %s) = %#v, want %#v", c.value, c.kind, got, c.want)
		}
	}
}

func TestDotKeysReachIntoJSONValues(t *testing.T) {
	config := map[string]any{
		"mail": map[string]any{"from": "a@b.c"},
		"list": []any{1, 2},
		"a.b":  3,
	}

	for key, want := range map[string]any{"mail.from": "a@b.c", "list.1": 2, "a.b": 3} {
		if got, ok := dotGet(config, key); !ok || got != want {
			t.Errorf("dotGet(%s) = %v, want %v", key, got, want)
		}
	}

	if _, ok := dotGet(config, "mail.to"); ok {
		t.Error("expected mail.to to be missing")
	}
}
