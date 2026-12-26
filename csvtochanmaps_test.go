package gocsv

import (
	"encoding/csv"
	"io"
	"reflect"
	"strings"
	"testing"
)

func collectChanMaps(t *testing.T, input string) ([]map[string]string, error) {
	t.Helper()
	c := make(chan map[string]string, 16)
	err := CSVToChanMaps(strings.NewReader(input), c)
	close(c)
	got := []map[string]string{}
	for m := range c {
		got = append(got, m)
	}
	return got, err
}

func TestCSVToChanMapsHonorsSetCSVReader(t *testing.T) {
	originalReader := currentCSVReader()
	defer SetCSVReader(originalReader)
	SetCSVReader(func(in io.Reader) CSVReader {
		r := csv.NewReader(in)
		r.Comma = ';'
		return r
	})

	got, err := collectChanMaps(t, "name;city\nAda;London\nRome;Rome\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"name": "Ada", "city": "London"},
		{"name": "Rome", "city": "Rome"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CSVToChanMaps returned %#v, want %#v", got, want)
	}
}

func TestCSVToChanMapsWithReusedRecords(t *testing.T) {
	originalReader := currentCSVReader()
	defer SetCSVReader(originalReader)
	SetCSVReader(func(in io.Reader) CSVReader {
		r := csv.NewReader(in)
		r.ReuseRecord = true
		return r
	})

	got, err := collectChanMaps(t, "name,city\nAda,London\nRome,Rome\n")
	if err != nil {
		t.Fatal(err)
	}
	want := []map[string]string{
		{"name": "Ada", "city": "London"},
		{"name": "Rome", "city": "Rome"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("CSVToChanMaps returned %#v, want %#v", got, want)
	}
}

func TestCSVToChanMapsRecordWidth(t *testing.T) {
	originalReader := currentCSVReader()
	defer SetCSVReader(originalReader)
	SetCSVReader(func(in io.Reader) CSVReader {
		r := csv.NewReader(in)
		r.FieldsPerRecord = -1
		return r
	})

	for _, tc := range []struct {
		name  string
		input string
	}{
		{"short", "name,city\nAda\n"},
		{"extra", "name,city\nAda,London,UK\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := collectChanMaps(t, tc.input); err == nil {
				t.Fatalf("expected error for %s record, got nil", tc.name)
			}
		})
	}
}
