package gocsv_test

import (
	"bytes"
	"encoding/csv"
	"errors"
	"strings"
	"testing"

	"github.com/gocarina/gocsv"
)

type nestedRates map[string]int
type priceSheet string

func (sheet *priceSheet) UnmarshalText(text []byte) error {
	var rates map[string]nestedRates
	if err := gocsv.UnmarshalCSVToMap(csv.NewReader(bytes.NewReader(text)), &rates); err != nil {
		return err
	}
	*sheet = priceSheet(text)
	return nil
}

func TestPropagateNestedConverterError(t *testing.T) {
	const cell = "name,rate\nUSD,4"
	var sheet priceSheet
	cause := sheet.UnmarshalText([]byte(cell))
	var missing gocsv.NoUnmarshalFuncError
	if !errors.As(cause, &missing) {
		t.Fatalf("expected a missing conversion for nestedRates, got %v", cause)
	}

	type item struct {
		Prices priceSheet `csv:"prices"`
		ID     int        `csv:"id"`
	}
	var rows []item
	var seen *csv.ParseError
	input := "id,prices\n1,\"" + cell + "\"\n"
	err := gocsv.UnmarshalWithErrorHandler(strings.NewReader(input), func(p *csv.ParseError) bool {
		seen = p
		return false
	}, &rows)
	if seen == nil || seen.Line != 2 || seen.Column != 2 || !errors.Is(seen, cause) {
		t.Fatalf("expected the converter error at record 2, field 2, got %v and rows %+v", seen, rows)
	}
	if !errors.As(err, &missing) || !errors.Is(err, cause) {
		t.Fatalf("returned error lost the converter cause: %v", err)
	}
}
