package gocsv

import (
	"bytes"
	"encoding/csv"
	"testing"
)

func TestMarshalChanUsesPointerReceiverMarshalerForValueRows(t *testing.T) {
	type item struct {
		Value RenamedFloat64Unmarshaler `csv:"value"`
	}
	for _, tc := range []struct {
		name string
		run  func(<-chan interface{}, CSVWriter) error
		want string
	}{
		{"with headers", MarshalChan, "value\n\"1,5\"\n\"2,5\"\n"},
		{"without headers", MarshalChanWithoutHeaders, "\"1,5\"\n\"2,5\"\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows := make(chan interface{}, 2)
			rows <- item{Value: 1.5}
			rows <- &item{Value: 2.5}
			close(rows)

			var out bytes.Buffer
			if err := tc.run(rows, csv.NewWriter(&out)); err != nil {
				t.Fatal(err)
			}
			if got := out.String(); got != tc.want {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}
