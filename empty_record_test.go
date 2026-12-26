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

type twoColumnRow struct {
	First  string `csv:"first"`
	Second string `csv:"second"`
}

// TestMarshalNilRowKeepsOneEmptyFieldPerColumn covers the shape a nil row has
// always had: one empty field per column, so a wider row is a line of
// separators rather than the blank line a single empty field writes.
func TestMarshalNilRowKeepsOneEmptyFieldPerColumn(t *testing.T) {
	wide := []*twoColumnRow{{First: "a", Second: "b"}, nil, {First: "c", Second: "d"}}
	out, err := MarshalString(&wide)
	if err != nil {
		t.Fatal(err)
	}
	if want := "first,second\na,b\n,\nc,d\n"; out != want {
		t.Errorf("multi-column nil row: got %q, want %q", out, want)
	}

	narrow := []*singleColumnRow{{Name: "first"}, nil, {Name: "third"}}
	out, err = MarshalString(&narrow)
	if err != nil {
		t.Fatal(err)
	}
	if want := "name\nfirst\n\nthird\n"; out != want {
		t.Errorf("single-column nil row: got %q, want %q", out, want)
	}

	// The wider row again through the interface path, which writes rows
	// dynamically rather than from a typed slice.
	out, err = MarshalString([]interface{}{twoColumnRow{"a", "b"}, (*twoColumnRow)(nil), twoColumnRow{"c", "d"}})
	if err != nil {
		t.Fatal(err)
	}
	if want := "first,second\na,b\n,\nc,d\n"; out != want {
		t.Errorf("multi-column nil row through interface: got %q, want %q", out, want)
	}
}

// countingWriter counts the writes that reach the destination.
type countingWriter struct {
	writes int
	bytes  strings.Builder
}

func (c *countingWriter) Write(p []byte) (int, error) {
	c.writes++
	return c.bytes.Write(p)
}

// TestMarshalEmptyRowsCostOneWrite covers the cost of the quoted record: a run
// of empty rows is held and written once, not flushed one row at a time.
func TestMarshalEmptyRowsCostOneWrite(t *testing.T) {
	const n = 100000
	rows := make([]singleColumnRow, n)

	var out countingWriter
	if err := Marshal(&rows, &out); err != nil {
		t.Fatal(err)
	}
	// Writes are bounded by the size of the output, not by the number of rows:
	// the buffer csv.Writer fills is the one the quoted record goes into.
	if out.writes > 100 {
		t.Errorf("writes to the destination: got %d, want at most 100", out.writes)
	}

	got := out.bytes.String()
	if want := "name\n" + strings.Repeat("\"\"\n", n); got != want {
		t.Errorf("marshaled: got %d bytes, want %d", len(got), len(want))
	}
	var back []singleColumnRow
	if err := UnmarshalString(got, &back); err != nil {
		t.Fatal(err)
	}
	if len(back) != n {
		t.Errorf("rows after round trip: got %d, want %d", len(back), n)
	}
}

// TestMarshalEmptyRowsKeepOrder covers the quoted record sitting between two
// ordinary rows, which is where a held or separately flushed record reorders.
func TestMarshalEmptyRowsKeepOrder(t *testing.T) {
	in := []singleColumnRow{{Name: "first"}, {Name: ""}, {Name: "third"}, {Name: ""}}
	out, err := MarshalString(&in)
	if err != nil {
		t.Fatal(err)
	}
	if want := "name\nfirst\n\"\"\nthird\n\"\"\n"; out != want {
		t.Errorf("marshaled: got %q, want %q", out, want)
	}

	// And a run of alternating rows costs writes by output size, not per row.
	const n = 100000
	rows := make([]singleColumnRow, n)
	for i := range rows {
		if i%2 == 1 {
			rows[i].Name = "x"
		}
	}
	var c countingWriter
	if err := Marshal(&rows, &c); err != nil {
		t.Fatal(err)
	}
	if c.writes > 100 {
		t.Errorf("alternating rows: got %d writes, want at most 100", c.writes)
	}
	if got, want := c.bytes.Len(), len("name\n")+n/2*len("\"\"\n")+n/2*len("x\n"); got != want {
		t.Errorf("alternating rows: got %d bytes, want %d", got, want)
	}
}
