package gocsv_test

import (
	"encoding/csv"
	"errors"
	"strings"
	"testing"

	"github.com/gocarina/gocsv"
)

type EmbeddedIgnoreSecret struct {
	Token string `csv:"token"`
}

type EmbeddedIgnorePublic struct {
	ID int `csv:"id"`
}

func TestEmbeddedStructIgnoreTag(t *testing.T) {
	t.Run("value", func(t *testing.T) {
		type row struct {
			Name                 string `csv:"name"`
			EmbeddedIgnoreSecret `csv:"-"`
		}

		got, err := gocsv.MarshalString([]row{{Name: "alice", EmbeddedIgnoreSecret: EmbeddedIgnoreSecret{Token: "secret"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "name\nalice\n"; got != want {
			t.Fatalf("MarshalString got %q, want %q", got, want)
		}

		var rows []row
		if err := gocsv.UnmarshalString("name,token\nalice,secret\n", &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Name != "alice" || rows[0].Token != "" {
			t.Fatalf("UnmarshalString got %+v, want ignored embedded struct", rows)
		}

		var headerless []row
		if err := gocsv.UnmarshalWithoutHeaders(strings.NewReader("alice,secret\n"), &headerless); err != nil {
			t.Fatal(err)
		}
		if len(headerless) != 1 || headerless[0].Name != "alice" || headerless[0].Token != "" {
			t.Fatalf("UnmarshalWithoutHeaders got %+v, want ignored embedded struct", headerless)
		}

		prev := gocsv.FailIfUnmatchedStructTags
		gocsv.FailIfUnmatchedStructTags = true
		defer func() { gocsv.FailIfUnmatchedStructTags = prev }()

		var strict []row
		if err := gocsv.UnmarshalString("name\nalice\n", &strict); err != nil {
			t.Fatalf("UnmarshalString with FailIfUnmatchedStructTags failed: %v", err)
		}

		um, err := gocsv.NewUnmarshaller(csv.NewReader(strings.NewReader("name,token\nalice,secret\n")), row{})
		if err != nil {
			t.Fatal(err)
		}
		if len(um.MismatchedStructFields) != 0 {
			t.Fatalf("MismatchedStructFields = %v, want empty", um.MismatchedStructFields)
		}
		v, err := um.Read()
		if err != nil {
			t.Fatal(err)
		}
		if gotRow := v.(row); gotRow.Name != "alice" || gotRow.Token != "" {
			t.Fatalf("Unmarshaller.Read got %+v, want ignored embedded struct", gotRow)
		}
	})

	t.Run("pointer", func(t *testing.T) {
		type row struct {
			Name                  string `csv:"name"`
			*EmbeddedIgnoreSecret `csv:"-"`
		}

		got, err := gocsv.MarshalString([]row{{Name: "alice", EmbeddedIgnoreSecret: &EmbeddedIgnoreSecret{Token: "secret"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "name\nalice\n"; got != want {
			t.Fatalf("MarshalString got %q, want %q", got, want)
		}

		var rows []row
		if err := gocsv.UnmarshalString("name,token\nalice,secret\n", &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Name != "alice" || rows[0].EmbeddedIgnoreSecret != nil {
			t.Fatalf("UnmarshalString got %+v, want nil embedded pointer", rows)
		}
	})

	t.Run("nested", func(t *testing.T) {
		type child struct {
			Public               string `csv:"public"`
			EmbeddedIgnoreSecret `csv:"-"`
		}
		type parent struct {
			Child child `csv:"child"`
		}

		got, err := gocsv.MarshalString([]parent{{Child: child{Public: "hello", EmbeddedIgnoreSecret: EmbeddedIgnoreSecret{Token: "secret"}}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "child.public\nhello\n"; got != want {
			t.Fatalf("MarshalString got %q, want %q", got, want)
		}

		var rows []parent
		if err := gocsv.UnmarshalString("child.public,child.token\nhello,secret\n", &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].Child.Public != "hello" || rows[0].Child.Token != "" {
			t.Fatalf("UnmarshalString got %+v, want ignored embedded struct", rows)
		}
	})

	t.Run("tag whitespace and options", func(t *testing.T) {
		type trimmedRow struct {
			Name                 string `csv:"name"`
			EmbeddedIgnoreSecret `csv:" - "`
		}
		type optionRow struct {
			Name                 string `csv:"name"`
			EmbeddedIgnoreSecret `csv:"-,omitempty"`
		}

		got, err := gocsv.MarshalString([]trimmedRow{{Name: "alice", EmbeddedIgnoreSecret: EmbeddedIgnoreSecret{Token: "secret"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "name\nalice\n"; got != want {
			t.Fatalf("trimmedRow MarshalString got %q, want %q", got, want)
		}

		got, err = gocsv.MarshalString([]optionRow{{Name: "alice", EmbeddedIgnoreSecret: EmbeddedIgnoreSecret{Token: "secret"}}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "name\nalice\n"; got != want {
			t.Fatalf("optionRow MarshalString got %q, want %q", got, want)
		}
	})

	t.Run("alongside promoted embedded struct", func(t *testing.T) {
		type row struct {
			EmbeddedIgnorePublic
			EmbeddedIgnoreSecret `csv:"-"`
		}

		got, err := gocsv.MarshalString([]row{{
			EmbeddedIgnorePublic: EmbeddedIgnorePublic{ID: 7},
			EmbeddedIgnoreSecret: EmbeddedIgnoreSecret{Token: "secret"},
		}})
		if err != nil {
			t.Fatal(err)
		}
		if want := "id\n7\n"; got != want {
			t.Fatalf("MarshalString got %q, want %q", got, want)
		}

		var rows []row
		if err := gocsv.UnmarshalString("id,token\n7,secret\n", &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 || rows[0].ID != 7 || rows[0].Token != "" {
			t.Fatalf("UnmarshalString got %+v, want ID=7 and empty Token", rows)
		}
	})

	t.Run("only ignored embedded struct", func(t *testing.T) {
		type row struct {
			EmbeddedIgnoreSecret `csv:"-"`
		}

		var rows []row
		if err := gocsv.UnmarshalString("token\nsecret\n", &rows); !errors.Is(err, gocsv.ErrNoStructTags) {
			t.Fatalf("UnmarshalString err = %v, want ErrNoStructTags", err)
		}
	})
}

type ExcludedCyclicEmbeddedNode struct {
	Name                        string `csv:"name"`
	*ExcludedCyclicEmbeddedNode `csv:"-"`
}

type CyclicEmbeddedNode struct {
	Name string `csv:"name"`
	*CyclicEmbeddedNode
}

func TestExcludedCyclicEmbeddedStruct(t *testing.T) {
	root := ExcludedCyclicEmbeddedNode{Name: "root"}
	root.ExcludedCyclicEmbeddedNode = &root

	got, err := gocsv.MarshalString([]ExcludedCyclicEmbeddedNode{root})
	if err != nil {
		t.Fatalf("MarshalString failed on excluded cyclic embedded struct: %v", err)
	}
	if want := "name\nroot\n"; got != want {
		t.Fatalf("MarshalString got %q, want %q", got, want)
	}

	var decoded []ExcludedCyclicEmbeddedNode
	if err := gocsv.UnmarshalString("name\nroot\n", &decoded); err != nil {
		t.Fatalf("UnmarshalString failed on excluded cyclic embedded struct: %v", err)
	}
	if len(decoded) != 1 || decoded[0].Name != "root" || decoded[0].ExcludedCyclicEmbeddedNode != nil {
		t.Fatalf("UnmarshalString got %+v", decoded)
	}

	if _, err := gocsv.MarshalString([]CyclicEmbeddedNode{{Name: "root"}}); err == nil || !strings.Contains(err.Error(), "cyclic struct type") {
		t.Fatalf("non-excluded cyclic embedded struct should still return cyclic error, got %v", err)
	}
}

type EmbeddedNormalized struct {
	Token string `csv:"token"`
}

func TestEmbeddedStructHeaderNormalizer(t *testing.T) {
	// Like many custom normalizers, this one panics on an empty string.
	gocsv.SetHeaderNormalizer(func(s string) string {
		return strings.ToUpper(s[:1]) + s[1:]
	})
	defer gocsv.SetHeaderNormalizer(gocsv.DefaultNameNormalizer())

	t.Run("untagged", func(t *testing.T) {
		type row struct {
			Name string `csv:"name"`
			EmbeddedNormalized
		}
		assertEmbeddedNormalized(t, []row{{"alice", EmbeddedNormalized{"abc"}}}, "Name,Token\nalice,abc\n")
	})

	t.Run("tag without a name", func(t *testing.T) {
		type row struct {
			Name               string `csv:"name"`
			EmbeddedNormalized `csv:",omitempty"`
		}
		assertEmbeddedNormalized(t, []row{{"alice", EmbeddedNormalized{"abc"}}}, "Name,Token\nalice,abc\n")
	})

	t.Run("ignored", func(t *testing.T) {
		type row struct {
			Name               string `csv:"name"`
			EmbeddedNormalized `csv:"-"`
		}
		assertEmbeddedNormalized(t, []row{{"alice", EmbeddedNormalized{"abc"}}}, "Name\nalice\n")
	})
}

func assertEmbeddedNormalized(t *testing.T, rows interface{}, want string) {
	t.Helper()

	got, err := gocsv.MarshalString(rows)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("MarshalString got %q, want %q", got, want)
	}
}
