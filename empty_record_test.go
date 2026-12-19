package gocsv

import (
	"encoding/csv"
	"strings"
	"testing"
)

type singleColumnRow struct {
	Name string `csv:"name"`
}

// TestMarshalQuotesLoneEmptyField covers the one record encoding/csv cannot
// express: a single field that is empty. Written unquoted it is a blank line,
// and a blank line is not a record, so the row vanished on the way back in.
func TestMarshalQuotesLoneEmptyField(t *testing.T) {
	in := []singleColumnRow{{Name: "first"}, {Name: ""}, {Name: "third"}}

	out, err := MarshalString(&in)
	if err != nil {
		t.Fatal(err)
	}
	want := "name\nfirst\n\"\"\nthird\n"
	if out != want {
		t.Errorf("marshaled: got %q, want %q", out, want)
	}

	var back []singleColumnRow
	if err := UnmarshalString(out, &back); err != nil {
		t.Fatal(err)
	}
	if len(back) != len(in) {
		t.Fatalf("rows after round trip: got %d (%#v), want %d", len(back), back, len(in))
	}
	for i := range in {
		if back[i] != in[i] {
			t.Errorf("row %d: got %#v, want %#v", i, back[i], in[i])
		}
	}
}

// TestMarshalKeepsCRLFForLoneEmptyField covers the same record on a writer set
// to CRLF line endings.
func TestMarshalKeepsCRLFForLoneEmptyField(t *testing.T) {
	in := []singleColumnRow{{Name: ""}}

	var sb strings.Builder
	w := getCSVWriter(&sb)
	w.UseCRLF = true
	if err := writeTo(w, &in, false); err != nil {
		t.Fatal(err)
	}
	if want := "name\r\n\"\"\r\n"; sb.String() != want {
		t.Errorf("marshaled: got %q, want %q", sb.String(), want)
	}
}

// TestUnmarshalStillSkipsBlankLines covers reading: a genuinely blank line in
// the data is still an empty line rather than an empty record, which is what
// every CSV reader does and what this change does not alter.
func TestUnmarshalStillSkipsBlankLines(t *testing.T) {
	var rows []singleColumnRow
	if err := UnmarshalString("name\nfirst\n\nthird\n", &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Name != "first" || rows[1].Name != "third" {
		t.Errorf("rows: got %#v, want first and third", rows)
	}

	// And the reader encoding/csv uses reads the quoted record as one field.
	records, err := csv.NewReader(strings.NewReader("name\n\"\"\n")).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 2 || len(records[1]) != 1 || records[1][0] != "" {
		t.Errorf("quoted record: got %#v, want one empty field", records)
	}
}
