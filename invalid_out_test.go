package gocsv

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
)

type invalidOutRow struct {
	A string `csv:"a"`
	B string `csv:"b"`
}

// TestUnmarshalNilOut checks that a nil destination returns an error instead of
// panicking in getConcreteReflectValueAndType.
func TestUnmarshalNilOut(t *testing.T) {
	const input = "a,b\n1,2\n"
	var (
		nilRows  *[]invalidOutRow
		nilArray *[1]invalidOutRow
		nilMap   *map[string]string
	)

	testCases := []struct {
		name string
		call func() error
	}{
		{"UnmarshalString(nil)", func() error { return UnmarshalString(input, nil) }},
		{"UnmarshalString(nil *[]T)", func() error { return UnmarshalString(input, nilRows) }},
		{"UnmarshalString(nil *[1]T)", func() error { return UnmarshalString(input, nilArray) }},
		{"UnmarshalBytes(nil *[]T)", func() error { return UnmarshalBytes([]byte(input), nilRows) }},
		{"Unmarshal(nil *[]T)", func() error { return Unmarshal(strings.NewReader(input), nilRows) }},
		{"UnmarshalWithoutHeaders(nil *[]T)", func() error {
			return UnmarshalWithoutHeaders(strings.NewReader("1,2\n"), nilRows)
		}},
		{"UnmarshalDecoder(nil *[]T)", func() error {
			return UnmarshalDecoder(newSimpleDecoderFromReader(strings.NewReader(input)), nilRows)
		}},
		{"UnmarshalCSVToMap(nil *map)", func() error {
			return UnmarshalCSVToMap(csvDecoder{getCSVReader(strings.NewReader(input))}, nilMap)
		}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("panic: %v", r)
					}
				}()
				err = tc.call()
			}()
			if !errors.Is(err, ErrNilValue) {
				t.Fatalf("err = %v, want ErrNilValue", err)
			}
		})
	}
}

func TestUnmarshalCSVToMapRequiresPointer(t *testing.T) {
	unmarshal := func(out interface{}) error {
		return UnmarshalCSVToMap(DefaultCSVReader(strings.NewReader("sku,qty\nA,12\n")), out)
	}

	var stock map[string]int
	if err := unmarshal(stock); err == nil {
		t.Error("expected an error for a nil map passed by value")
	}
	stock = map[string]int{"B": 3}
	if err := unmarshal(stock); err == nil {
		t.Error("expected an error for a populated map passed by value")
	}
	if len(stock) != 1 || stock["B"] != 3 {
		t.Fatalf("invalid destination was modified: %v", stock)
	}
	if err := unmarshal(&stock); err != nil {
		t.Fatal(err)
	}
	if len(stock) != 1 || stock["A"] != 12 {
		t.Errorf("expected replacement of the destination map, got %v", stock)
	}
}

func TestUnmarshalChannelDestinations(t *testing.T) {
	for _, tc := range []struct {
		name      string
		unmarshal func(io.Reader, interface{}) error
		input     string
	}{
		{"with headers", UnmarshalToChan, "a,b\n1,2\n"},
		{"without headers", UnmarshalToChanWithoutHeaders, "1,2\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, dst := range []interface{}{[]invalidOutRow{}, [1]invalidOutRow{}, make(<-chan invalidOutRow, 1)} {
				if err := tc.unmarshal(strings.NewReader(tc.input), dst); err == nil {
					t.Errorf("expected error for %T", dst)
				}
			}

			var nilChan chan invalidOutRow
			if err := tc.unmarshal(strings.NewReader(""), nilChan); !errors.Is(err, ErrNilValue) {
				t.Errorf("nil channel: got %v, want ErrNilValue", err)
			}

			rows := make(chan invalidOutRow, 1)
			if err := tc.unmarshal(strings.NewReader(tc.input), (chan<- invalidOutRow)(rows)); err != nil {
				t.Fatal(err)
			}
			if len(rows) != 1 || <-rows != (invalidOutRow{"1", "2"}) {
				t.Error("expected one decoded row")
			}
			select {
			case _, ok := <-rows:
				if ok {
					t.Error("unexpected extra row")
				}
			default:
				t.Error("channel not closed")
			}
		})
	}
}

func TestUnmarshalRejectsChannelForBatch(t *testing.T) {
	rows := make(chan invalidOutRow, 1)
	if err := UnmarshalString("a,b\n1,2\n", rows); err == nil {
		t.Error("expected an error for a channel destination")
	}
	if err := UnmarshalWithoutHeaders(strings.NewReader("1,2\n"), rows); err == nil {
		t.Error("expected an error for a channel destination without headers")
	}
}

// TestMarshalNilValue checks the same for the encoder side.
func TestMarshalNilValue(t *testing.T) {
	var buf bytes.Buffer
	var nilRows *[]invalidOutRow

	if err := Marshal(nil, &buf); !errors.Is(err, ErrNilValue) {
		t.Fatalf("Marshal(nil) err = %v, want ErrNilValue", err)
	}
	if err := Marshal(nilRows, &buf); !errors.Is(err, ErrNilValue) {
		t.Fatalf("Marshal(nil *[]T) err = %v, want ErrNilValue", err)
	}
}

func TestUnmarshalArrayDestination(t *testing.T) {
	const input = "a,b\n1,2\n"
	var rows [1]invalidOutRow
	t.Run("with headers", func(t *testing.T) {
		if err := UnmarshalString(input, rows); err == nil {
			t.Error("expected an error for an array passed by value")
		}
	})
	t.Run("without headers", func(t *testing.T) {
		if err := UnmarshalWithoutHeaders(strings.NewReader("1,2\n"), rows); err == nil {
			t.Error("expected an error for an array passed by value")
		}
	})

	if err := UnmarshalString("a,b\n", rows); err != nil {
		t.Fatalf("header-only input: %v", err)
	}
	if err := UnmarshalString(input, &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0] != (invalidOutRow{"1", "2"}) {
		t.Errorf("unexpected array row: %v", rows[0])
	}
}
