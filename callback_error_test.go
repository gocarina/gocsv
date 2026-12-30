package gocsv

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

type callbackErrorRecord struct {
	Value string `csv:"value"`
}

func TestCallbackPanicLeavesNextRowUnread(t *testing.T) {
	decoder := newSimpleDecoderFromReader(strings.NewReader("value\nfirst\nsecond\n"))
	got := recoverValue(func() {
		_ = UnmarshalDecoderToCallback(decoder, func(row callbackErrorRecord) {
			panic(row.Value)
		})
	})
	if got != "first" {
		t.Fatalf("got panic %v, want first", got)
	}
	row, err := decoder.GetCSVRow()
	if err != nil || len(row) != 1 || row[0] != "second" {
		t.Fatalf("next row = %v, %v, want [second], nil", row, err)
	}
}

func TestCallbackLargeValue(t *testing.T) {
	// A callback can take a value larger than the 64 KiB channel element limit.
	type record struct {
		Value string        `csv:"value"`
		Pad   [1 << 16]byte `csv:"-"`
	}
	var got string
	err := UnmarshalStringToCallback("value\nfirst\n", func(row record) { got = row.Value })
	if err != nil || got != "first" {
		t.Fatalf("got %q, %v, want first, nil", got, err)
	}
}

type callbackEOFReader struct {
	io.Reader
	eof chan struct{}
}

func (r *callbackEOFReader) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		close(r.eof)
	}
	return n, err
}

func TestCallbackErrorDrainsParser(t *testing.T) {
	for _, tail := range []string{"", "second\nthird\n", "\"bad\n"} {
		t.Run(tail, func(t *testing.T) {
			expected := errors.New("stop callback")
			reader := &callbackEOFReader{strings.NewReader("value\nfirst\n" + tail), make(chan struct{})}
			calls := 0
			err := UnmarshalToCallback(reader, func(callbackErrorRecord) error { calls++; return expected })
			if err != expected {
				t.Fatalf("got %v, want original callback error", err)
			}
			if calls != 1 {
				t.Fatalf("callback called %d times", calls)
			}
			select {
			case <-reader.eof:
			default:
				t.Fatal("parser was abandoned before reaching EOF")
			}
		})
	}
}

func TestUnmarshalToCallbackWithErrorPreservesFirstError(t *testing.T) {
	want := errors.New("stop callback")
	calls := 0
	err := UnmarshalStringToCallbackWithError("value\nfirst\nsecond\n\"bad\n", func(callbackErrorRecord) error {
		calls++
		return want
	})
	if err != want {
		t.Fatalf("got %v, want original callback error", err)
	}
	if calls != 1 {
		t.Fatalf("callback called %d times, want 1", calls)
	}
}

func TestUnmarshalDecoderToCallbackErrorDrainsParser(t *testing.T) {
	for _, tail := range []string{"", "second\nthird\n", "\"bad\n"} {
		want := errors.New("stop callback")
		reader := &callbackEOFReader{strings.NewReader("value\nfirst\n" + tail), make(chan struct{})}
		calls := 0
		err := UnmarshalDecoderToCallback(NewSimpleDecoderFromCSVReader(DefaultCSVReader(reader)), func(callbackErrorRecord) error { calls++; return want })
		if err != want || calls != 1 {
			t.Fatalf("tail %q: got err=%v calls=%d, want %v and 1 call", tail, err, calls, want)
		}
		select {
		case <-reader.eof:
		default:
			t.Fatalf("tail %q: parser was abandoned before reaching EOF", tail)
		}
	}
}

type callbackPanicRecord struct {
	Err error `csv:"err"`
}

func recoverValue(f func()) (v interface{}) {
	defer func() { v = recover() }()
	f()
	return nil
}

func TestCallbackPanicReachesCaller(t *testing.T) {
	const in = "err\nx\n"
	want := recoverValue(func() {
		var rows []callbackPanicRecord
		_ = UnmarshalString(in, &rows)
	})
	if want == nil {
		t.Fatal("Unmarshal did not panic")
	}
	for name, f := range map[string]func(){
		"UnmarshalToCallback": func() {
			_ = UnmarshalStringToCallback(in, func(callbackPanicRecord) {})
		},
		"UnmarshalDecoderToCallback": func() {
			_ = UnmarshalDecoderToCallback(newSimpleDecoderFromReader(strings.NewReader(in)), func(callbackPanicRecord) {})
		},
		"UnmarshalToCallbackWithError": func() {
			_ = UnmarshalStringToCallbackWithError(in, func(callbackPanicRecord) error { return nil })
		},
	} {
		t.Run(name, func(t *testing.T) {
			if got := recoverValue(f); fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("got panic %v, want %v", got, want)
			}
		})
	}
}

func TestInvalidCallbacks(t *testing.T) {
	var withError func(callbackErrorRecord) error
	var withoutError func(callbackErrorRecord)
	for _, cb := range []interface{}{nil, "not a function", withError} {
		if err := UnmarshalStringToCallbackWithError("value\nhello\n", cb); err == nil {
			t.Errorf("expected an error for callback %T", cb)
		}
	}
	for _, cb := range []interface{}{nil, "not a function", withoutError} {
		decoder := NewSimpleDecoderFromCSVReader(DefaultCSVReader(strings.NewReader("value\nhello\n")))
		if err := UnmarshalDecoderToCallback(decoder, cb); err == nil {
			t.Errorf("expected an error for decoder callback %T", cb)
		}
	}
}
