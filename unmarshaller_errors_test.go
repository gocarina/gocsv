package gocsv_test

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/gocarina/gocsv"
)

// Skip only records whose quantity is marked N/A.
func ExampleUnmarshaller_Read_skipInvalidRows() {
	type item struct {
		Name     string
		Quantity int
	}
	input := "Name,Quantity\napples,3\npears,N/A\nplums,5\n"
	um, err := gocsv.NewUnmarshaller(csv.NewReader(strings.NewReader(input)), item{})
	if err != nil {
		fmt.Println(err)
		return
	}
	for {
		row, err := um.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			var numErr *strconv.NumError
			if errors.As(err, &numErr) && numErr.Num == "N/A" {
				continue
			}
			fmt.Println(err)
			return
		}
		fmt.Println(row)
	}
	// Output:
	// {apples 3}
	// {plums 5}
}

var errInvalidCode = errors.New("invalid code")

type checkedCode string

func (c *checkedCode) UnmarshalCSV(s string) error {
	if s == "bad" {
		return errInvalidCode
	}
	*c = checkedCode(s)
	return nil
}

func TestReadUnmatchedPreservesFieldError(t *testing.T) {
	type record struct{ Code checkedCode }
	input := "Code,Note\nbad,first\nok,second\n"
	um, err := gocsv.NewUnmarshaller(csv.NewReader(strings.NewReader(input)), record{})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := um.ReadUnmatched(); !errors.Is(err, errInvalidCode) {
		t.Fatalf("expected wrapped converter error, got %v", err)
	}
	row, extra, err := um.ReadUnmatched()
	if err != nil {
		t.Fatal(err)
	}
	if row != (record{Code: "ok"}) || extra["Note"] != "second" {
		t.Fatalf("unexpected next record: %v, %v", row, extra)
	}
}
