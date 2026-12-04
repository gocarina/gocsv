package gocsv

import (
	"encoding/csv"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestUnmarshalUTF8BOMHeader(t *testing.T) {
	// Excel writes a UTF-8 byte order mark in front of the first header.
	const in = "\uFEFFName,Email\nJohn,john@example.com\n"
	type person struct {
		Name  string `csv:"Name"`
		Email string `csv:"Email"`
	}
	want := []person{{Name: "John", Email: "john@example.com"}}

	FailIfUnmatchedStructTags = true
	defer func() { FailIfUnmatchedStructTags = false }()

	t.Run("Unmarshal", func(t *testing.T) {
		var out []person
		if err := UnmarshalString(in, &out); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(out, want) {
			t.Fatalf("got %+v, want %+v", out, want)
		}
	})

	t.Run("UnmarshalToChan", func(t *testing.T) {
		c := make(chan person, len(want))
		if err := UnmarshalStringToChan(in, c); err != nil {
			t.Fatal(err)
		}
		var out []person
		for p := range c {
			out = append(out, p)
		}
		if !reflect.DeepEqual(out, want) {
			t.Fatalf("got %+v, want %+v", out, want)
		}
	})

	t.Run("Unmarshaller", func(t *testing.T) {
		um, err := NewUnmarshaller(csv.NewReader(strings.NewReader(in)), person{})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(um.Headers, []string{"Name", "Email"}) {
			t.Fatalf("got headers %q", um.Headers)
		}
		if len(um.MismatchedHeaders) != 0 || len(um.MismatchedStructFields) != 0 {
			t.Fatalf("got mismatched headers %q and struct fields %q", um.MismatchedHeaders, um.MismatchedStructFields)
		}
	})

	t.Run("FailIfDoubleHeaderNames", func(t *testing.T) {
		FailIfDoubleHeaderNames = true
		defer func() { FailIfDoubleHeaderNames = false }()
		var out []person
		err := UnmarshalString("\uFEFFName,Name,Email\nJohn,Jane,john@example.com\n", &out)
		if !errors.Is(err, ErrDoubleHeaderNames) {
			t.Fatalf("expected ErrDoubleHeaderNames, got %v", err)
		}
	})

	t.Run("SetHeaderNormalizer", func(t *testing.T) {
		// A normalizer that maps known names gets the header without the mark.
		aliases := map[string]string{"nome": "Name"}
		SetHeaderNormalizer(func(s string) string {
			if name, ok := aliases[s]; ok {
				return name
			}
			return s
		})
		defer SetHeaderNormalizer(DefaultNameNormalizer())
		var out []person
		if err := UnmarshalString("\uFEFFnome,Email\nJohn,john@example.com\n", &out); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(out, want) {
			t.Fatalf("got %+v, want %+v", out, want)
		}
	})

	t.Run("CSVToMaps", func(t *testing.T) {
		m, err := CSVToMaps(strings.NewReader(in))
		if err != nil {
			t.Fatal(err)
		}
		want := []map[string]string{{"Name": "John", "Email": "john@example.com"}}
		if !reflect.DeepEqual(m, want) {
			t.Fatalf("got %q, want %q", m, want)
		}
	})

	t.Run("CSVToChanMaps", func(t *testing.T) {
		c := make(chan map[string]string, 1)
		if err := CSVToChanMaps(strings.NewReader(in), c); err != nil {
			t.Fatal(err)
		}
		if got := <-c; got["Name"] != "John" {
			t.Fatalf("got %q", got)
		}
	})
}
