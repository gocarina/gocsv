package gocsv

import (
	"encoding/csv"
	"errors"
	"strings"
	"testing"
)

func TestNewUnmarshallerNilTemplate(t *testing.T) {
	reader := csv.NewReader(strings.NewReader("name\nAda\n"))
	if _, err := NewUnmarshaller(reader, nil); !errors.Is(err, ErrNilValue) {
		t.Fatalf("NewUnmarshaller(nil) error = %v; want ErrNilValue", err)
	}
}

func TestNewUnmarshallerTypedNilTemplate(t *testing.T) {
	type row struct {
		Name string `csv:"name"`
	}
	reader := csv.NewReader(strings.NewReader("name\nAda\n"))
	var template *row
	um, err := NewUnmarshaller(reader, template)
	if err != nil {
		t.Fatal(err)
	}
	value, err := um.Read()
	if err != nil || value.(*row).Name != "Ada" {
		t.Fatalf("Read = %v, %v; want *row with name Ada", value, err)
	}
}
