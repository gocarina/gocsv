// Copyright 2014 Jonathan Picques. All rights reserved.
// Use of this source code is governed by a MIT license
// The license can be found in the LICENSE file.

// The GoCSV package aims to provide easy CSV serialization and deserialization to the golang programming language

package gocsv

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
)

// FailIfUnmatchedStructTags indicates whether it is considered an error when there is an unmatched
// struct tag.
var FailIfUnmatchedStructTags = false

// FailIfDoubleHeaderNames indicates whether it is considered an error when a header name is repeated
// in the csv header.
var FailIfDoubleHeaderNames = false

// ShouldAlignDuplicateHeadersWithStructFieldOrder indicates whether we should align duplicate CSV
// headers per their alignment in the struct definition.
var ShouldAlignDuplicateHeadersWithStructFieldOrder = false

// PromoteUnexportedEmbeddedStructs indicates whether the exported fields of an embedded struct
// of an unexported type are mapped to CSV columns, as encoding/json does. It is off by default,
// so existing output does not change. An embedded pointer to such a struct is always ignored.
// Field mappings are cached per type, so set it before the first Marshal or Unmarshal.
var PromoteUnexportedEmbeddedStructs = false

// TagName defines key in the struct field's tag to scan
var TagName = "csv"

// TagSeparator defines seperator string for multiple csv tags in struct fields
var TagSeparator = ","

// FieldSeperator defines how to combine parent struct with child struct
var FieldsCombiner = "."

// Normalizer is a function that takes and returns a string. It is applied to
// struct and header field values before they are compared. It can be used to alter
// names for comparison. For instance, you could allow case insensitive matching
// or convert '-' to '_'.
type Normalizer func(string) string

// ErrorHandler decides whether to continue after a field conversion error.
// Returning true continues with the next field in the same row. Changes made
// by a custom unmarshaler before it returned the error are not rolled back.
// Returning false stops decoding and returns the error.
type ErrorHandler func(*csv.ParseError) bool

// headerNormalization is the Normalizer in use together with the struct infos
// built with it. SetHeaderNormalizer replaces both at once, so it is safe to
// call while other goroutines are reading or writing CSV.
type headerNormalization struct {
	normalize   Normalizer
	structInfos sync.Map
}

// currentHeaderNormalization holds a *headerNormalization, initially with a nop Normalizer.
var currentHeaderNormalization atomic.Value

func init() {
	currentHeaderNormalization.Store(&headerNormalization{normalize: DefaultNameNormalizer()})
}

func loadHeaderNormalization() *headerNormalization {
	return currentHeaderNormalization.Load().(*headerNormalization)
}

func normalizeName(name string) string {
	return loadHeaderNormalization().normalize(name)
}

// DefaultNameNormalizer is a nop Normalizer.
func DefaultNameNormalizer() Normalizer { return func(s string) string { return s } }

// SetHeaderNormalizer sets the normalizer used to normalize struct and header field names.
func SetHeaderNormalizer(f Normalizer) {
	// The struct infos are rebuilt from scratch, as they hold normalized names.
	currentHeaderNormalization.Store(&headerNormalization{normalize: f})
}

// --------------------------------------------------------------------------
// CSVWriter used to format CSV

var selfCSVWriter = DefaultCSVWriter
var selfCSVWriterMutex sync.RWMutex

// DefaultCSVWriter is the default SafeCSVWriter used to format CSV (cf. csv.NewWriter)
func DefaultCSVWriter(out io.Writer) *SafeCSVWriter {
	writer := NewSafeCSVWriter(csv.NewWriter(out))

	// As only one rune can be defined as a CSV separator, we are going to trim
	// the custom tag separator and use the first rune.
	if runes := []rune(strings.TrimSpace(TagSeparator)); len(runes) > 0 {
		writer.Comma = runes[0]
	}

	return writer
}

// SetCSVWriter sets the SafeCSVWriter used to format CSV.
// It is safe to call while other goroutines marshal. Each call to Marshal
// uses the factory selected when it starts. To use different settings for
// different files concurrently, pass a writer to MarshalCSV instead.
func SetCSVWriter(csvWriter func(io.Writer) *SafeCSVWriter) {
	selfCSVWriterMutex.Lock()
	defer selfCSVWriterMutex.Unlock()
	selfCSVWriter = csvWriter
}

func currentCSVWriter() func(io.Writer) *SafeCSVWriter {
	selfCSVWriterMutex.RLock()
	defer selfCSVWriterMutex.RUnlock()
	return selfCSVWriter
}

func getCSVWriter(out io.Writer) *SafeCSVWriter {
	return currentCSVWriter()(out)
}

// --------------------------------------------------------------------------
// CSVReader used to parse CSV

var selfCSVReader = DefaultCSVReader
var selfCSVReaderMutex sync.RWMutex

// DefaultCSVReader is the default CSV reader used to parse CSV (cf. csv.NewReader)
func DefaultCSVReader(in io.Reader) CSVReader {
	return csv.NewReader(in)
}

// LazyCSVReader returns a lazy CSV reader, with LazyQuotes and TrimLeadingSpace.
func LazyCSVReader(in io.Reader) CSVReader {
	csvReader := csv.NewReader(in)
	csvReader.LazyQuotes = true
	csvReader.TrimLeadingSpace = true
	return csvReader
}

// SetCSVReader sets the CSV reader used to parse CSV.
// It is safe to call while other goroutines decode, but each decode uses whichever
// reader is set when it starts. To parse files with different settings at the same
// time, pass a reader configured for each file to UnmarshalCSV instead.
func SetCSVReader(csvReader func(io.Reader) CSVReader) {
	selfCSVReaderMutex.Lock()
	defer selfCSVReaderMutex.Unlock()
	selfCSVReader = csvReader
}

func currentCSVReader() func(io.Reader) CSVReader {
	selfCSVReaderMutex.RLock()
	defer selfCSVReaderMutex.RUnlock()
	return selfCSVReader
}

func getCSVReader(in io.Reader) CSVReader {
	return currentCSVReader()(in)
}

// --------------------------------------------------------------------------
// Marshal functions

// MarshalFile saves the interface as CSV in the file.
func MarshalFile(in interface{}, file *os.File) (err error) {
	return Marshal(in, file)
}

// MarshalString returns the CSV string from the interface.
func MarshalString(in interface{}) (out string, err error) {
	bufferString := bytes.NewBufferString(out)
	if err := Marshal(in, bufferString); err != nil {
		return "", err
	}
	return bufferString.String(), nil
}

// MarshalStringWithoutHeaders returns the CSV string from the interface.
func MarshalStringWithoutHeaders(in interface{}) (out string, err error) {
	bufferString := bytes.NewBufferString(out)
	if err := MarshalWithoutHeaders(in, bufferString); err != nil {
		return "", err
	}
	return bufferString.String(), nil
}

// MarshalBytes returns the CSV bytes from the interface.
func MarshalBytes(in interface{}) (out []byte, err error) {
	bufferString := bytes.NewBuffer(out)
	if err := Marshal(in, bufferString); err != nil {
		return nil, err
	}
	return bufferString.Bytes(), nil
}

// MarshalBytesWithoutHeaders returns the CSV bytes from the interface.
func MarshalBytesWithoutHeaders(in interface{}) (out []byte, err error) {
	bufferString := bytes.NewBuffer(out)
	if err := MarshalWithoutHeaders(in, bufferString); err != nil {
		return nil, err
	}
	return bufferString.Bytes(), nil
}

// Marshal writes the rows in a slice or array to out.
// A slice or array of interface values must be non-empty. Its rows must be
// structs or pointers to structs with the same CSV columns in the same order.
func Marshal(in interface{}, out io.Writer) (err error) {
	writer := getCSVWriter(out)
	return writeTo(writer, in, false)
}

// MarshalWithoutHeaders returns the CSV in writer from the interface.
func MarshalWithoutHeaders(in interface{}, out io.Writer) (err error) {
	writer := getCSVWriter(out)
	return writeTo(writer, in, true)
}

// MarshalChan returns the CSV read from the channel.
// All rows must produce the same column names in the same order as the first row.
func MarshalChan(c <-chan interface{}, out CSVWriter) error {
	return writeFromChan(out, c, false)
}

// MarshalChanWithoutHeaders returns the CSV read from the channel.
// The column names and order must match the first row, as in MarshalChan.
func MarshalChanWithoutHeaders(c <-chan interface{}, out CSVWriter) error {
	return writeFromChan(out, c, true)
}

// MarshalCSV returns the CSV in writer from the interface.
func MarshalCSV(in interface{}, out CSVWriter) (err error) {
	return writeTo(out, in, false)
}

// MarshalCSVWithoutHeaders returns the CSV in writer from the interface.
func MarshalCSVWithoutHeaders(in interface{}, out CSVWriter) (err error) {
	return writeTo(out, in, true)
}

// --------------------------------------------------------------------------
// Unmarshal functions

// UnmarshalFile parses the CSV from the file in the interface.
func UnmarshalFile(in *os.File, out interface{}) error {
	return Unmarshal(in, out)
}

// UnmarshalMultipartFile parses CSV from a multipart file. It returns an error
// wrapping ErrNilValue if in is nil or points to a nil interface.
// To pass a multipart.File by value, call Unmarshal directly.
func UnmarshalMultipartFile(in *multipart.File, out interface{}) error {
	if in == nil || *in == nil {
		return fmt.Errorf("%w: %T", ErrNilValue, in)
	}
	return Unmarshal(convertTo(in), out)
}

// UnmarshalFileWithErrorHandler parses the CSV from the file in the interface.
func UnmarshalFileWithErrorHandler(in *os.File, errHandler ErrorHandler, out interface{}) error {
	return UnmarshalWithErrorHandler(in, errHandler, out)
}

// UnmarshalString parses the CSV from the string in the interface.
func UnmarshalString(in string, out interface{}) error {
	return Unmarshal(strings.NewReader(in), out)
}

// UnmarshalBytes parses the CSV from the bytes in the interface.
func UnmarshalBytes(in []byte, out interface{}) error {
	return Unmarshal(bytes.NewReader(in), out)
}

// Unmarshal parses the CSV from the reader in the interface.
func Unmarshal(in io.Reader, out interface{}) error {
	return readTo(newSimpleDecoderFromReader(in), out)
}

// UnmarshalWithErrorHandler decodes CSV records into a slice or array.
// The decoder sizes the output slice before converting fields. If decoding
// stops on a field error, only rows before the failing row have been stored.
// Later entries may still contain values from a reused slice.
func UnmarshalWithErrorHandler(in io.Reader, errHandle ErrorHandler, out interface{}) error {
	return readToWithErrorHandler(newSimpleDecoderFromReader(in), errHandle, out)
}

// UnmarshalWithRowErrorHandler reads CSV records into a pointer to a slice of
// structs or struct pointers. On the first CSV parse or conversion error in a
// data record, skip decides whether to discard that record and read the next.
// A nil skip or a false result stops decoding. Header and I/O errors always
// stop decoding. In each case out contains only the complete records read so far.
//
// The CSV reader reports positions for syntax errors. Conversion errors use
// one-based record and field numbers, counting the header as record one.
// To continue within the same record instead, use UnmarshalWithErrorHandler.
func UnmarshalWithRowErrorHandler(in io.Reader, skip func(*csv.ParseError) bool, out interface{}) error {
	dest, typ, err := getConcreteReflectValueAndType(out)
	if err != nil {
		return err
	}
	if typ.Kind() != reflect.Slice || !dest.CanSet() {
		return fmt.Errorf("expected a pointer to a slice, got %T", out)
	}
	rows := reflect.Zero(typ)
	err = readRecords(newSimpleDecoderFromReader(in), typ, recordHandler{
		skipRow: func(e *csv.ParseError) bool { return skip != nil && skip(e) },
		emit:    func(row reflect.Value) { rows = reflect.Append(rows, row) },
	})
	dest.Set(rows)
	if err == io.EOF {
		return ErrEmptyCSVFile
	}
	return err
}

// UnmarshalWithoutHeaders parses the CSV from the reader in the interface.
func UnmarshalWithoutHeaders(in io.Reader, out interface{}) error {
	return readToWithoutHeaders(newSimpleDecoderFromReader(in), out)
}

// UnmarshalCSVWithoutHeaders parses a headerless CSV with passed in CSV reader
func UnmarshalCSVWithoutHeaders(in CSVReader, out interface{}) error {
	return readToWithoutHeaders(csvDecoder{in}, out)
}

// UnmarshalDecoder parses the CSV from the decoder in the interface
func UnmarshalDecoder(in Decoder, out interface{}) error {
	return readTo(in, out)
}

// UnmarshalCSV parses the CSV from the reader in the interface.
func UnmarshalCSV(in CSVReader, out interface{}) error {
	return readTo(csvDecoder{in}, out)
}

// UnmarshalCSVToMap parses a CSV of 2 columns into a map.
func UnmarshalCSVToMap(in CSVReader, out interface{}) error {
	decoder := NewSimpleDecoderFromCSVReader(in)
	header, err := decoder.GetCSVRow()
	if err != nil {
		return err
	}
	if len(header) != 2 {
		return fmt.Errorf("maps can only be created for csv of two columns")
	}
	outValue, outType, err := getConcreteReflectValueAndType(out)
	if err != nil {
		return err
	}
	if outType.Kind() != reflect.Map {
		return fmt.Errorf("cannot use " + outType.String() + ", only map supported")
	}
	keyType := outType.Key()
	valueType := outType.Elem()
	outValue.Set(reflect.MakeMap(outType))
	for {
		key := reflect.New(keyType)
		value := reflect.New(valueType)
		line, err := decoder.GetCSVRow()
		if err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		if len(line) != 2 {
			return fmt.Errorf("maps can only be created for csv of two columns")
		}
		if err := setField(key.Elem(), line[0], false); err != nil {
			return err
		}
		if err := setField(value.Elem(), line[1], false); err != nil {
			return err
		}
		outValue.SetMapIndex(key.Elem(), value.Elem())
	}
	return nil
}

// UnmarshalToChan parses the CSV from the reader and send each value in the chan c.
// The channel must have a concrete type.
func UnmarshalToChan(in io.Reader, c interface{}) error {
	if c == nil {
		return fmt.Errorf("goscv: channel is %v", c)
	}
	return readEach(newSimpleDecoderFromReader(in), nil, c)
}

// UnmarshalToChanWithErrorHandler parses the CSV from the reader in the interface.
func UnmarshalToChanWithErrorHandler(in io.Reader, errorHandler ErrorHandler, c interface{}) error {
	if c == nil {
		return fmt.Errorf("goscv: channel is %v", c)
	}
	return readEach(newSimpleDecoderFromReader(in), errorHandler, c)
}

// UnmarshalToChanWithoutHeaders parses the CSV from the reader and send each value in the chan c.
// The channel must have a concrete type.
func UnmarshalToChanWithoutHeaders(in io.Reader, c interface{}) error {
	if c == nil {
		return fmt.Errorf("goscv: channel is %v", c)
	}
	return readEachWithoutHeaders(newSimpleDecoderFromReader(in), c)
}

// UnmarshalDecoderToChan parses the CSV from the decoder and send each value in the chan c.
// The channel must have a concrete type.
func UnmarshalDecoderToChan(in SimpleDecoder, c interface{}) error {
	if c == nil {
		return fmt.Errorf("goscv: channel is %v", c)
	}
	return readEach(in, nil, c)
}

// UnmarshalStringToChan parses the CSV from the string and send each value in the chan c.
// The channel must have a concrete type.
func UnmarshalStringToChan(in string, c interface{}) error {
	return UnmarshalToChan(strings.NewReader(in), c)
}

// UnmarshalBytesToChan parses the CSV from the bytes and send each value in the chan c.
// The channel must have a concrete type.
func UnmarshalBytesToChan(in []byte, c interface{}) error {
	return UnmarshalToChan(bytes.NewReader(in), c)
}

// unmarshalResult is the result of a decode that runs in its own goroutine.
type unmarshalResult struct {
	err      error
	panicked bool
	value    interface{}
}

// forwardPanic sends a panic of the goroutine that decodes on res.
// It must be deferred in that goroutine.
func forwardPanic(res chan<- unmarshalResult) {
	if r := recover(); r != nil {
		res <- unmarshalResult{panicked: true, value: r}
	}
}

// get returns the error of the decode. If the decode panicked, get panics with the
// same value in the caller's goroutine, so the caller can recover it as with Unmarshal.
func (r unmarshalResult) get() error {
	if r.panicked {
		panic(r.value)
	}
	return r.err
}

// UnmarshalToCallback parses the CSV from the reader and send each value to the given func f.
// The func must look like func(Struct). If its last return value is an error,
// the parser is drained without further callback calls before returning that error.
func UnmarshalToCallback(in io.Reader, f interface{}) error {
	return unmarshalToCallback(in, f, false)
}

// UnmarshalToCallbackWithoutHeaders decodes every record, including the first,
// by struct field order. It accepts the same callbacks as UnmarshalToCallback.
// An empty CSV returns ErrEmptyCSVFile without calling f.
func UnmarshalToCallbackWithoutHeaders(in io.Reader, f interface{}) error {
	return unmarshalToCallback(in, f, true)
}

func unmarshalToCallback(in io.Reader, f interface{}, withoutHeaders bool) error {
	valueFunc := reflect.ValueOf(f)
	if valueFunc.Kind() != reflect.Func || valueFunc.IsNil() {
		return fmt.Errorf("the given callback must be a non-nil function")
	}
	t := valueFunc.Type()
	if t.NumIn() != 1 {
		return fmt.Errorf("the given function must have exactly one parameter")
	}
	readRows := UnmarshalToChan
	if withoutHeaders {
		readRows = UnmarshalToChanWithoutHeaders
	}
	cerr := make(chan unmarshalResult)
	c := reflect.MakeChan(reflect.ChanOf(reflect.BothDir, t.In(0)), 0)
	go func() {
		defer forwardPanic(cerr)
		cerr <- unmarshalResult{err: readRows(in, c.Interface())}
	}()
	var callbackErr error
	seenRow := false
	for {
		v, ok := c.Recv()
		if !ok {
			break
		}
		seenRow = true
		if callbackErr != nil {
			continue // Drain the producer without invoking the callback again.
		}
		callResults := valueFunc.Call([]reflect.Value{v})
		// Preserve a callback error while allowing the producer to finish.
		if len(callResults) > 0 {
			if err, ok := callResults[len(callResults)-1].Interface().(error); ok {
				callbackErr = err
			}
		}
	}
	err := (<-cerr).get()
	if callbackErr != nil {
		return callbackErr
	}
	if err == nil && withoutHeaders && !seenRow {
		return ErrEmptyCSVFile
	}
	return err
}

// UnmarshalDecoderToCallback parses the CSV from the decoder and send each value to the given func f.
// The func must look like func(Struct).
func UnmarshalDecoderToCallback(in SimpleDecoder, f interface{}) error {
	valueFunc := reflect.ValueOf(f)
	if valueFunc.Kind() != reflect.Func || valueFunc.IsNil() {
		return fmt.Errorf("the given callback must be a non-nil function")
	}
	t := valueFunc.Type()
	if t.NumIn() != 1 {
		return fmt.Errorf("the given function must have exactly one parameter")
	}
	cerr := make(chan unmarshalResult)
	c := reflect.MakeChan(reflect.ChanOf(reflect.BothDir, t.In(0)), 0)
	go func() {
		defer forwardPanic(cerr)
		cerr <- unmarshalResult{err: UnmarshalDecoderToChan(in, c.Interface())}
	}()
	for {
		select {
		case res := <-cerr:
			return res.get()
		default:
		}
		v, notClosed := c.Recv()
		if !notClosed || v.Interface() == nil {
			break
		}
		valueFunc.Call([]reflect.Value{v})
	}
	return (<-cerr).get()
}

// UnmarshalBytesToCallback parses the CSV from the bytes and send each value to the given func f.
// The func must look like func(Struct).
func UnmarshalBytesToCallback(in []byte, f interface{}) error {
	return UnmarshalToCallback(bytes.NewReader(in), f)
}

// UnmarshalStringToCallback parses the CSV from the string and send each value to the given func f.
// The func must look like func(Struct).
func UnmarshalStringToCallback(in string, c interface{}) (err error) {
	return UnmarshalToCallback(strings.NewReader(in), c)
}

// UnmarshalToCallbackWithError parses the CSV from the reader and
// send each value to the given func f.
//
// If func returns error, it will stop processing, drain the
// parser and propagate the error to caller.
//
// The func must look like func(Struct) error.
func UnmarshalToCallbackWithError(in io.Reader, f interface{}) error {
	valueFunc := reflect.ValueOf(f)
	if valueFunc.Kind() != reflect.Func || valueFunc.IsNil() {
		return fmt.Errorf("the given callback must be a non-nil function")
	}
	t := valueFunc.Type()
	if t.NumIn() != 1 {
		return fmt.Errorf("the given function must have exactly one parameter")
	}
	if t.NumOut() != 1 {
		return fmt.Errorf("the given function must have exactly one return value")
	}
	if !isErrorType(t.Out(0)) {
		return fmt.Errorf("the given function must only return error")
	}

	return UnmarshalToCallback(in, f)
}

// UnmarshalBytesToCallbackWithError parses the CSV from the bytes and
// send each value to the given func f.
//
// If func returns error, it will stop processing, drain the
// parser and propagate the error to caller.
//
// The func must look like func(Struct) error.
func UnmarshalBytesToCallbackWithError(in []byte, f interface{}) error {
	return UnmarshalToCallbackWithError(bytes.NewReader(in), f)
}

// UnmarshalStringToCallbackWithError parses the CSV from the string and
// send each value to the given func f.
//
// If func returns error, it will stop processing, drain the
// parser and propagate the error to caller.
//
// The func must look like func(Struct) error.
func UnmarshalStringToCallbackWithError(in string, c interface{}) (err error) {
	return UnmarshalToCallbackWithError(strings.NewReader(in), c)
}

// CSVToMap creates a simple map from a CSV of 2 columns.
func CSVToMap(in io.Reader) (map[string]string, error) {
	decoder := newSimpleDecoderFromReader(in)
	header, err := decoder.GetCSVRow()
	if err != nil {
		return nil, err
	}
	if len(header) != 2 {
		return nil, fmt.Errorf("maps can only be created for csv of two columns")
	}
	m := make(map[string]string)
	for {
		line, err := decoder.GetCSVRow()
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		if len(line) != 2 {
			return nil, fmt.Errorf("maps can only be created for csv of two columns")
		}
		m[line[0]] = line[1]
	}
	return m, nil
}

// CSVToMaps takes a reader and returns an array of dictionaries, using the header row as the keys
func CSVToMaps(reader io.Reader) ([]map[string]string, error) {
	r := getCSVReader(reader)
	rows := []map[string]string{}
	var header []string
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if header == nil {
			// Readers may reuse the record slice on the next call to Read.
			if record != nil {
				header = make([]string, len(record))
				copy(header, record)
			}
		} else {
			dict := map[string]string{}
			// A custom reader may allow variable-width records. Only map
			// columns that have both a header and a cell in this row.
			for i := 0; i < len(header) && i < len(record); i++ {
				dict[header[i]] = record[i]
			}
			rows = append(rows, dict)
		}
	}
	return rows, nil
}

// CSVToChanMaps parses the CSV from the reader and send a dictionary in the chan c, using the header row as the keys.
func CSVToChanMaps(reader io.Reader, c chan<- map[string]string) error {
	r := getCSVReader(reader)
	var header []string
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if header == nil {
			// Readers may reuse the record slice on the next call to Read.
			if record != nil {
				header = make([]string, len(record))
				copy(header, record)
			}
		} else {
			if len(record) != len(header) {
				return fmt.Errorf("record has %d fields, header has %d fields", len(record), len(header))
			}
			dict := map[string]string{}
			for i := range header {
				dict[header[i]] = record[i]
			}
			c <- dict
		}
	}
	return nil
}
