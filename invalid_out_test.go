package gocsv

import (
	"bytes"
	"errors"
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
