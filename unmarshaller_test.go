package gocsv

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestUnmarshallerLongRow(t *testing.T) {
	type sample struct {
		FieldA string `csv:"field_a"`
		FieldB string `csv:"field_b"`
	}
	const csvContents = `field_a,field_b
a,b
c,d,e
`

	reader := csv.NewReader(strings.NewReader(csvContents))
	reader.FieldsPerRecord = -1
	um, err := NewUnmarshaller(reader, sample{})
	if err != nil {
		t.Fatalf("Error calling NewUnmarshaller: %#v", err)
	}

	obj, err := um.Read()
	if err != nil {
		t.Fatalf("Error calling Read(): %#v", err)
	}
	if obj.(sample).FieldA != "a" || obj.(sample).FieldB != "b" {
		t.Fatalf("Unepxected result from Read(): %#v", obj)
	}

	obj, err = um.Read()
	if err != nil {
		t.Fatalf("Error calling Read(): %#v", err)
	}
	if obj.(sample).FieldA != "c" || obj.(sample).FieldB != "d" {
		t.Fatalf("Unepxected result from Read(): %#v", obj)
	}

	obj, err = um.Read()
	if err != io.EOF {
		t.Fatalf("Unepxected result from Read(): (%#v, %#v)", obj, err)
	}
}

func TestUnmarshalListOfStructsAfterMarshal(t *testing.T) {

	type Additional struct {
		Value string
	}

	type Option struct {
		Additional []*Additional
		Key        string
	}

	inData := []*Option{
		{
			Key: "test",
		},
	}

	// First, marshal our test data to a CSV format
	buffer := new(bytes.Buffer)
	innerWriter := csv.NewWriter(buffer)
	innerWriter.Comma = '|'
	csvWriter := NewSafeCSVWriter(innerWriter)
	if err := MarshalCSV(inData, csvWriter); err != nil {
		t.Fatalf("Error marshalling data to CSV: %#v", err)
	}

	if buffer.String() != "Additional|Key\nnull|test\n" {
		t.Fatalf("Marshalled data had an unexpected form of %s", buffer.Bytes())
	}

	// Next, attempt to unmarshal our test data from a CSV format
	var outData []*Option
	innerReader := csv.NewReader(buffer)
	innerReader.Comma = '|'
	if err := UnmarshalCSV(innerReader, &outData); err != nil {
		t.Fatalf("Error unmarshalling data from CSV: %#v", err)
	}

	// Finally, verify the data
	if len(outData) != 1 {
		t.Fatalf("Data expected to have one entry, had %d entries", len(outData))
	} else if len(outData[0].Additional) != 0 {
		t.Fatalf("Data Additional field expected to be empty, had length of %d", len(outData[0].Additional))
	} else if outData[0].Key != "test" {
		t.Fatalf("Data Key field did not contain expected value, had %q", outData[0].Key)
	}
}

func TestUnmarshallerRenormalizeHeaders(t *testing.T) {
	type sample struct {
		FieldA string `csv:"field_a_map"`
		FieldB string `csv:"field_b_map"`
	}
	const csvContents = `field_a,field_b
a,b
c,d,e
`

	headerNormalizer := func(headers []string) []string {
		normalizedHeaders := make([]string, len(headers))
		for i, header := range headers {
			normalizedHeader := header
			switch header {
			case "field_a":
				normalizedHeader = "field_a_map"
			case "field_b":
				normalizedHeader = "field_b_map"
			}
			normalizedHeaders[i] = normalizedHeader
		}
		return normalizedHeaders
	}

	reader := csv.NewReader(strings.NewReader(csvContents))
	reader.FieldsPerRecord = -1
	um, err := NewUnmarshaller(reader, sample{})
	if err != nil {
		t.Fatalf("Error calling NewUnmarshaller: %#v", err)
	}

	err = um.RenormalizeHeaders(headerNormalizer)
	if err != nil {
		t.Fatalf("Error calling RenormalizeHeaders: %#v", err)
	}

	obj, err := um.Read()
	if err != nil {
		t.Fatalf("Error calling Read(): %#v", err)
	}
	if obj.(sample).FieldA != "a" || obj.(sample).FieldB != "b" {
		t.Fatalf("Unepxected result from Read(): %#v", obj)
	}

	obj, err = um.Read()
	if err != nil {
		t.Fatalf("Error calling Read(): %#v", err)
	}
	if obj.(sample).FieldA != "c" || obj.(sample).FieldB != "d" {
		t.Fatalf("Unepxected result from Read(): %#v", obj)
	}

	obj, err = um.Read()
	if err != io.EOF {
		t.Fatalf("Unepxected result from Read(): (%#v, %#v)", obj, err)
	}
}

func TestUnmarshallerFailedHeaderRemapPreservesMapping(t *testing.T) {
	previous := FailIfDoubleHeaderNames
	FailIfDoubleHeaderNames = true
	t.Cleanup(func() { FailIfDoubleHeaderNames = previous })

	type sample struct {
		Known string `csv:"known"`
	}
	const input = "known,extra\nfirst,second\n"
	um, err := NewUnmarshaller(csv.NewReader(strings.NewReader(input)), sample{})
	if err != nil {
		t.Fatal(err)
	}

	err = um.RenormalizeHeaders(func(headers []string) []string {
		headers[1] = headers[0]
		return headers
	})
	if err == nil {
		t.Fatal("expected a duplicate header error")
	}
	if got := strings.Join(um.Headers, ","); got != "known,extra" {
		t.Errorf("headers after rejected remap = %q, want known,extra", got)
	}
	row, unmatched, err := um.ReadUnmatched()
	if err != nil {
		t.Fatal(err)
	}
	if row != (sample{Known: "first"}) || len(unmatched) != 1 || unmatched["extra"] != "second" {
		t.Fatalf("ReadUnmatched returned %#v and %#v", row, unmatched)
	}
}

func TestUnmarshallerDefaultValues(t *testing.T) {
	type sample struct {
		Name string `csv:"name"`
		Qty  int    `csv:"qty,default=42"`
		Tier string `csv:"tier,default=basic"`
	}

	const doc = "name,qty,tier\nalice,,\n"

	um, err := NewUnmarshaller(csv.NewReader(strings.NewReader(doc)), sample{})
	if err != nil {
		t.Fatal(err)
	}
	got, err := um.Read()
	if err != nil {
		t.Fatal(err)
	}

	// readTo and readEach already apply fieldInfo.defaultValue for an empty cell.
	want := sample{Name: "alice", Qty: 42, Tier: "basic"}
	if got != want {
		t.Errorf("expected %+v, got %+v", want, got)
	}
}

func TestUnmarshallerFailIfUnmatchedStructTags(t *testing.T) {
	type sample struct {
		Name string `csv:"name"`
		Qty  int    `csv:"qty"`
	}

	previous := FailIfUnmatchedStructTags
	FailIfUnmatchedStructTags = true
	defer func() { FailIfUnmatchedStructTags = previous }()

	// readTo and readEach already return ErrUnmatchedStructTags for this header.
	_, err := NewUnmarshaller(csv.NewReader(strings.NewReader("name\nalice\n")), sample{})
	if !errors.Is(err, ErrUnmatchedStructTags) {
		t.Errorf("header missing the qty column: got err=%v, want ErrUnmatchedStructTags", err)
	}

	if _, err := NewUnmarshaller(csv.NewReader(strings.NewReader("name,qty\nalice,1\n")), sample{}); err != nil {
		t.Errorf("header carrying every tag: got err=%v, want nil", err)
	}

	FailIfUnmatchedStructTags = false
	if _, err := NewUnmarshaller(csv.NewReader(strings.NewReader("name\nalice\n")), sample{}); err != nil {
		t.Errorf("flag off: got err=%v, want nil", err)
	}
}
