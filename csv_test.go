package gocsv

import (
	"encoding/csv"
	"errors"
	"io"
	"mime/multipart"
	"strings"
	"sync"
	"testing"
)

type multipartTestFile struct{ *strings.Reader }

func (multipartTestFile) Close() error { return nil }

func TestUnmarshalMultipartFile(t *testing.T) {
	var empty multipart.File
	var file multipart.File = multipartTestFile{strings.NewReader("name\nalice\n")}
	for _, tc := range []struct {
		name    string
		in      *multipart.File
		wantErr error
	}{
		{"nil pointer", nil, ErrNilValue},
		{"nil interface", &empty, ErrNilValue},
		{"valid file", &file, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var rows []struct {
				Name string `csv:"name"`
			}
			var err error
			if p := recoverValue(func() { err = UnmarshalMultipartFile(tc.in, &rows) }); p != nil {
				t.Fatalf("UnmarshalMultipartFile panicked: %v", p)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got error %v, want %v", err, tc.wantErr)
			}
			if err == nil && (len(rows) != 1 || rows[0].Name != "alice") {
				t.Fatalf("unexpected rows: %+v", rows)
			}
		})
	}
}

func TestUnmarshalToCallback_ReaderError(t *testing.T) {
	type Dummy struct{}
	var reader = &errorReader{}

	err := UnmarshalToCallback(reader, func(Dummy) {})
	if !errors.Is(err, readerErr) {
		t.Error("UnmarshalToCallback should return first reader error")
	}

	err = UnmarshalDecoderToCallback(newSimpleDecoderFromReader(reader), func(Dummy) {})
	if !errors.Is(err, readerErr) {
		t.Error("UnmarshalDecoderToCallback should return first reader error")
	}

	err = UnmarshalToCallbackWithError(reader, func(Dummy) error { return nil })
	if !errors.Is(err, readerErr) {
		t.Error("UnmarshalToCallbackWithError should return first reader error")
	}
}

func TestSetHeaderNormalizerWhileUnmarshaling(t *testing.T) {
	defer SetHeaderNormalizer(DefaultNameNormalizer())

	type row struct {
		ID   string `csv:"id"`
		Name string `csv:"name"`
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			SetHeaderNormalizer(strings.ToLower)
		}()
		go func() {
			defer wg.Done()
			var rows []row
			if err := UnmarshalString("id,name\n1,foo\n", &rows); err != nil {
				t.Error(err)
				return
			}
			if len(rows) != 1 || rows[0].ID != "1" || rows[0].Name != "foo" {
				t.Errorf("unexpected rows: %+v", rows)
			}
		}()
	}
	wg.Wait()
}

func TestSetCSVReaderWhileUnmarshaling(t *testing.T) {
	defer SetCSVReader(DefaultCSVReader)

	commaReader := func(in io.Reader) CSVReader {
		r := csv.NewReader(in)
		r.Comma = ','
		return r
	}
	tabReader := func(in io.Reader) CSVReader {
		r := csv.NewReader(in)
		r.Comma = '\t'
		return r
	}

	type row struct {
		Name string `csv:"name"`
	}

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				SetCSVReader(commaReader)
				SetCSVReader(tabReader)
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				var rows []row
				if err := UnmarshalString("name\nfoo\n", &rows); err != nil {
					t.Error(err)
					return
				}
				if len(rows) != 1 || rows[0].Name != "foo" {
					t.Errorf("unexpected rows: %+v", rows)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func TestSetCSVWriterWhileMarshaling(t *testing.T) {
	defer SetCSVWriter(DefaultCSVWriter)
	tabWriter := func(out io.Writer) *SafeCSVWriter {
		w := DefaultCSVWriter(out)
		w.Comma = '\t'
		return w
	}

	type row struct {
		ID   int    `csv:"id"`
		Name string `csv:"name"`
	}
	rows := []row{{ID: 1, Name: "foo"}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			SetCSVWriter(tabWriter)
			SetCSVWriter(DefaultCSVWriter)
		}
	}()
	for i := 0; i < 100; i++ {
		got, err := MarshalString(rows)
		if err != nil {
			t.Error(err)
			break
		}
		if got != "id,name\n1,foo\n" && got != "id\tname\n1\tfoo\n" {
			t.Errorf("unexpected CSV: %q", got)
			break
		}
	}
	<-done
}

type errorReader struct{}

func (e *errorReader) Read([]byte) (n int, err error) {
	return 0, readerErr
}

var readerErr = errors.New("reader error")
