package gocsv

import (
	"encoding/csv"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestRemoveZeroWidthChars(t *testing.T) {
	for input, want := range map[string]string{
		"column_name":                 "column_name",
		"\uFEFFa\u200Bb\u200C界\u200D": "ab界",
		"\u200B\u200B":                "",
		"é\u200A\u200E":               "é\u200A\u200E",
	} {
		if got := removeZeroWidthChars(input); got != want {
			t.Errorf("removeZeroWidthChars(%q) = %q, want %q", input, got, want)
		}
	}
}

func BenchmarkNewUnmarshallerHeaders(b *testing.B) {
	for _, width := range []int{1, 32, 128} {
		b.Run(strconv.Itoa(width), func(b *testing.B) {
			fields := make([]reflect.StructField, width)
			headers := make([]string, width)
			for i := range headers {
				headers[i] = "Column" + strconv.Itoa(i)
				fields[i] = reflect.StructField{Name: headers[i], Type: reflect.TypeOf("")}
			}
			out := reflect.New(reflect.StructOf(fields)).Interface()
			input := strings.Join(headers, ",") + "\n"
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := NewUnmarshaller(csv.NewReader(strings.NewReader(input)), out); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
