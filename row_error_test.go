package gocsv_test

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/gocarina/gocsv"
)

func ExampleUnmarshalWithRowErrorHandler() {
	type item struct {
		Name  string
		Count int
	}
	input := "Name,Count\napples,3\npears,N/A\nplums,0\n"
	var items []item
	err := gocsv.UnmarshalWithRowErrorHandler(strings.NewReader(input), func(e *csv.ParseError) bool {
		var n *strconv.NumError
		return errors.As(e, &n) && n.Num == "N/A"
	}, &items)
	fmt.Println(items, err)
	// Output:
	// [{apples 3} {plums 0}] <nil>
}

func TestSkipInvalidRows(t *testing.T) {
	type row struct {
		Code  checkedCode
		Count int
	}
	const input = "Code,Count\na,1\none,two,three\nbad,oops\nb,no\nc,3\n"
	rows := []*row{{Code: "old"}, {}, {}}
	var rejected []*csv.ParseError
	err := gocsv.UnmarshalWithRowErrorHandler(strings.NewReader(input), func(e *csv.ParseError) bool {
		rejected = append(rejected, e)
		return true
	}, &rows)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(rows, []*row{{"a", 1}, {"c", 3}}) {
		t.Fatalf("expected only a and c, got %v", rows)
	}
	if len(rejected) != 3 {
		t.Fatalf("expected one error per rejected row, got %v", rejected)
	}
	for i, want := range []struct {
		column int
		cause  error
	}{{1, csv.ErrFieldCount}, {1, errInvalidCode}, {2, strconv.ErrSyntax}} {
		e := rejected[i]
		if e.StartLine != i+3 || e.Line != i+3 || e.Column != want.column || !errors.Is(e, want.cause) {
			t.Errorf("rejected[%d] = %+v, want record %d, column %d, cause %v", i, *e, i+3, want.column, want.cause)
		}
	}
}

func TestRowErrorStopsAtRejectedRecord(t *testing.T) {
	type row struct{ Count int }
	const input = "Count\n1\nbad\n3\n"
	var rows []row
	var rejected *csv.ParseError
	err := gocsv.UnmarshalWithRowErrorHandler(strings.NewReader(input), func(e *csv.ParseError) bool {
		rejected = e
		return false
	}, &rows)
	if rejected == nil || err != rejected || !reflect.DeepEqual(rows, []row{{1}}) {
		t.Fatalf("rows = %v, err = %v, handler received %v", rows, err, rejected)
	}
}

func TestRowErrorHandlerFatalErrors(t *testing.T) {
	for _, tc := range []struct {
		input io.Reader
		want  error
	}{
		{strings.NewReader(""), gocsv.ErrEmptyCSVFile},
		{strings.NewReader("a\"b\nok\n"), csv.ErrBareQuote},
		{io.MultiReader(strings.NewReader("Code\na\n"), iotest.ErrReader(io.ErrUnexpectedEOF)), io.ErrUnexpectedEOF},
	} {
		var rows []struct{ Code string }
		err := gocsv.UnmarshalWithRowErrorHandler(tc.input, func(e *csv.ParseError) bool {
			t.Fatalf("unexpected row error: %v", e)
			return false
		}, &rows)
		if !errors.Is(err, tc.want) {
			t.Fatalf("got %v, want %v", err, tc.want)
		}
	}
}

func TestRowErrorHandlerDestination(t *testing.T) {
	type row struct{ Count int }
	const input = "Count\n1\ninvalid\n3\n"
	for _, out := range []interface{}{nil, (*[]row)(nil), []row{}, &[3]row{}} {
		if err := gocsv.UnmarshalWithRowErrorHandler(strings.NewReader(input), nil, out); err == nil {
			t.Errorf("accepted %T, want a pointer to a slice", out)
		}
	}
	var rows []row
	err := gocsv.UnmarshalWithRowErrorHandler(strings.NewReader(input), nil, &rows)
	if !errors.Is(err, strconv.ErrSyntax) || !reflect.DeepEqual(rows, []row{{1}}) {
		t.Fatalf("nil handler: rows = %v, err = %v", rows, err)
	}
}
