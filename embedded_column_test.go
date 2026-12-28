package gocsv

import (
	"testing"
	"time"
)

type EmbeddedID int

func TestEmbeddedNonStructWithTagName(t *testing.T) {
	type row struct {
		EmbeddedID `csv:"id"`
		time.Time  `csv:"created"`
		Name       string `csv:"name"`
	}
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	const content = "id,created,name\n7,2026-01-02T03:04:05Z,a\n"

	out, err := MarshalString([]row{{EmbeddedID: 7, Time: created, Name: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if out != content {
		t.Errorf("marshal: got %q, want %q", out, content)
	}

	var rows []row
	if err := UnmarshalString(content, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].EmbeddedID != 7 || !rows[0].Time.Equal(created) || rows[0].Name != "a" {
		t.Errorf("unmarshal: got %+v", rows)
	}
}

func TestEmbeddedNonStructWithoutTagName(t *testing.T) {
	type row struct {
		EmbeddedID
		time.Time `csv:"-"`
		Name      string `csv:"name"`
	}

	out, err := MarshalString([]row{{EmbeddedID: 7, Name: "a"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "name\na\n"; out != want {
		t.Errorf("marshal: got %q, want %q", out, want)
	}
}
