package gocsv

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"reflect"
)

var (
	ErrUnmatchedStructTags = errors.New("unmatched struct tags")
	ErrDoubleHeaderNames   = errors.New("double header names")
)

// Decoder .
type Decoder interface {
	GetCSVRows() ([][]string, error)
}

// SimpleDecoder .
type SimpleDecoder interface {
	GetCSVRow() ([]string, error)
	GetCSVRows() ([][]string, error)
}

type CSVReader interface {
	Read() ([]string, error)
	ReadAll() ([][]string, error)
}

type csvDecoder struct {
	CSVReader
}

func newSimpleDecoderFromReader(r io.Reader) SimpleDecoder {
	return csvDecoder{getCSVReader(r)}
}

var (
	ErrEmptyCSVFile = errors.New("empty csv file given")
	ErrNoStructTags = errors.New("no csv struct tags found")
)

// NewSimpleDecoderFromCSVReader creates a SimpleDecoder, which may be passed
// to the UnmarshalDecoder* family of functions, from a CSV reader. Note that
// encoding/csv.Reader implements CSVReader, so you can pass one of those
// directly here.
func NewSimpleDecoderFromCSVReader(r CSVReader) SimpleDecoder {
	return csvDecoder{r}
}

func (c csvDecoder) GetCSVRows() ([][]string, error) {
	return c.ReadAll()
}

func (c csvDecoder) GetCSVRow() ([]string, error) {
	return c.Read()
}

// mismatchStructFields lists the struct fields the file has no column for, which
// is what Unmarshaller.MismatchedStructFields reports. It is about the file, not
// about csv tags: a field tagged for another encoder is listed too.
func mismatchStructFields(structInfo []fieldInfo, headers []string) []string {
	return unmatchedStructFields(structInfo, headers, false)
}

// unmatchedStructFields is the shared walk. skipOtherTags leaves out fields whose
// only tag belongs to another encoder: such a field is mapped by its own name, so
// a missing column says nothing about a csv tag the caller got wrong. Only the
// unmatched-tag check passes true; the report wants them.
func unmatchedStructFields(structInfo []fieldInfo, headers []string, skipOtherTags bool) []string {
	missing := make([]string, 0)
	if len(structInfo) == 0 {
		return missing
	}

	headerMap := make(map[string]struct{}, len(headers))
	for idx := range headers {
		headerMap[headers[idx]] = struct{}{}
	}

	for _, info := range structInfo {
		if skipOtherTags && info.otherTag {
			continue
		}
		found := false
		for _, key := range info.keys {
			if _, ok := headerMap[key]; ok {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, info.keys...)
		}
	}
	return missing
}

func mismatchHeaderFields(structInfo []fieldInfo, headers []string) []string {
	missing := make([]string, 0)
	if len(headers) == 0 {
		return missing
	}

	keyMap := make(map[string]struct{})
	for _, info := range structInfo {
		for _, key := range info.keys {
			keyMap[key] = struct{}{}
		}
	}

	for _, header := range headers {
		if _, ok := keyMap[header]; !ok {
			missing = append(missing, header)
		}
	}
	return missing
}

// maybeMissingStructFields fails on csv tags the caller got wrong. A field that
// carries only another encoder's tag has no csv tag to be wrong about, so it is
// skipped here even though the report above still lists it.
func maybeMissingStructFields(structInfo []fieldInfo, headers []string) error {
	missing := unmatchedStructFields(structInfo, headers, true)
	if len(missing) != 0 {
		return fmt.Errorf("found unmatched struct field with tags %v, %w", missing, ErrUnmatchedStructTags)
	}
	return nil
}

// Check that no header name is repeated twice
func maybeDoubleHeaderNames(headers []string) error {
	headerMap := make(map[string]bool, len(headers))
	for _, v := range headers {
		if _, ok := headerMap[v]; ok {
			return fmt.Errorf("repeated header name: %v, %w", v, ErrDoubleHeaderNames)
		}
		headerMap[v] = true
	}
	return nil
}

// apply normalizer func to headers
func normalizeHeaders(headers []string) []string {
	out := make([]string, len(headers))
	for i, h := range headers {
		out[i] = normalizeName(h)
	}
	return out
}

// convertTo converts multipart file to io.Reader
func convertTo(file *multipart.File) io.Reader {
	return io.Reader(*file)
}

func readTo(decoder Decoder, out interface{}) error {
	return readToWithErrorHandler(decoder, nil, out)
}

func readToWithErrorHandler(decoder Decoder, errHandler ErrorHandler, out interface{}) error {
	outValue, outType, err := getConcreteReflectValueAndType(out) // Get the concrete type (not pointer) (Slice<?> or Array<?>)
	if err != nil {
		return err
	}
	if err := ensureOutType(outType); err != nil {
		return err
	}
	outInnerWasPointer, outInnerType := getConcreteContainerInnerType(outType) // Get the concrete inner type (not pointer) (Container<"?">)
	if err := ensureOutInnerType(outInnerType); err != nil {
		return err
	}
	csvRows, err := decoder.GetCSVRows() // Get the CSV csvRows
	if err != nil {
		return err
	}
	if len(csvRows) == 0 {
		return ErrEmptyCSVFile
	}
	if err := ensureOutCapacity(&outValue, len(csvRows)); err != nil { // Ensure the container is big enough to hold the CSV content
		return err
	}
	outInnerStructInfo := getStructInfo(outInnerType) // Get the inner struct info to get CSV annotations
	if outInnerStructInfo.Err != nil {
		return outInnerStructInfo.Err
	}
	if len(outInnerStructInfo.Fields) == 0 {
		return ErrNoStructTags
	}

	headers := normalizeHeaders(csvRows[0])
	body := csvRows[1:]

	csvHeadersLabels := make(map[int]*fieldInfo, len(outInnerStructInfo.Fields)) // Used to store the correspondance header <-> position in CSV

	headerCount := map[string]int{}
	for i, csvColumnHeader := range headers {
		curHeaderCount := headerCount[csvColumnHeader]
		if fieldInfo := getCSVFieldPosition(csvColumnHeader, outInnerStructInfo, curHeaderCount); fieldInfo != nil {
			csvHeadersLabels[i] = fieldInfo
			if ShouldAlignDuplicateHeadersWithStructFieldOrder {
				curHeaderCount++
				headerCount[csvColumnHeader] = curHeaderCount
			}
		}
	}

	if FailIfUnmatchedStructTags {
		if err := maybeMissingStructFields(outInnerStructInfo.Fields, headers); err != nil {
			return err
		}
	}
	if FailIfDoubleHeaderNames {
		if err := maybeDoubleHeaderNames(headers); err != nil {
			return err
		}
	}

	for i, csvRow := range body {
		outInner := createNewOutInner(outInnerWasPointer, outInnerType)
		objectIface := outInner.Interface()
		if !outInnerWasPointer {
			objectIface = outInner.Addr().Interface()
		}
		fieldTypeUnmarshallerWithKeys, withFieldsOK := objectIface.(TypeUnmarshalCSVWithFields)
		for j, csvColumnContent := range csvRow {
			if withFieldsOK {
				// Extra columns have no header to pass to the custom unmarshaler.
				if j >= len(headers) {
					continue
				}
				if err := fieldTypeUnmarshallerWithKeys.UnmarshalCSVWithFields(headers[j], csvColumnContent); err != nil {
					parseError := csv.ParseError{
						Line:   i + 2, //add 2 to account for the header & 0-indexing of arrays
						Column: j + 1,
						Err:    err,
					}
					if errHandler == nil || !errHandler(&parseError) {
						return &parseError
					}
				}
				continue
			}

			if fieldInfo, ok := csvHeadersLabels[j]; ok { // Position found accordingly to header name
				value := csvColumnContent
				if value == "" {
					value = fieldInfo.defaultValue
				}
				if err := setInnerField(&outInner, outInnerWasPointer, fieldInfo.IndexChain, value, fieldInfo.omitEmpty); err != nil { // Set field of struct
					parseError := csv.ParseError{
						Line:   i + 2, //add 2 to account for the header & 0-indexing of arrays
						Column: j + 1,
						Err:    err,
					}
					if errHandler == nil || !errHandler(&parseError) {
						return &parseError
					}
				}
			}
		}

		outValue.Index(i).Set(outInner)
	}
	return nil
}

func readEach(decoder SimpleDecoder, errHandler ErrorHandler, c interface{}) error {
	outValue, outType, err := getConcreteReflectValueAndType(c) // Get the concrete type (not pointer)
	if err != nil {
		return err
	}
	if err := ensureOutChannel(outValue); err != nil {
		return err
	}
	defer outValue.Close()
	return readRecords(decoder, outType, recordHandler{fieldError: errHandler, emit: outValue.Send})
}

type recordHandler struct {
	fieldError ErrorHandler               // continue with the next field
	skipRow    func(*csv.ParseError) bool // discard the record on its first error
	emit       func(reflect.Value)
}

func readRecords(decoder SimpleDecoder, outType reflect.Type, handler recordHandler) error {
	headers, err := decoder.GetCSVRow()
	if err != nil {
		return err
	}
	headers = normalizeHeaders(headers)

	outInnerWasPointer, outInnerType := getConcreteContainerInnerType(outType) // Get the concrete inner type (not pointer) (Container<"?">)
	if err := ensureOutInnerType(outInnerType); err != nil {
		return err
	}
	outInnerStructInfo := getStructInfo(outInnerType) // Get the inner struct info to get CSV annotations
	if outInnerStructInfo.Err != nil {
		return outInnerStructInfo.Err
	}
	if len(outInnerStructInfo.Fields) == 0 {
		return ErrNoStructTags
	}
	csvHeadersLabels := make(map[int]*fieldInfo, len(outInnerStructInfo.Fields)) // Used to store the correspondance header <-> position in CSV
	headerCount := map[string]int{}
	for i, csvColumnHeader := range headers {
		curHeaderCount := headerCount[csvColumnHeader]
		if fieldInfo := getCSVFieldPosition(csvColumnHeader, outInnerStructInfo, curHeaderCount); fieldInfo != nil {
			csvHeadersLabels[i] = fieldInfo
			if ShouldAlignDuplicateHeadersWithStructFieldOrder {
				curHeaderCount++
				headerCount[csvColumnHeader] = curHeaderCount
			}
		}
	}
	if err := maybeMissingStructFields(outInnerStructInfo.Fields, headers); err != nil {
		if FailIfUnmatchedStructTags {
			return err
		}
	}
	if FailIfDoubleHeaderNames {
		if err := maybeDoubleHeaderNames(headers); err != nil {
			return err
		}
	}

	errHandler := handler.fieldError
	decode := func(i int, line []string) *csv.ParseError {
		outInner := createNewOutInner(outInnerWasPointer, outInnerType)
		objectIface := outInner.Interface()
		if !outInnerWasPointer {
			objectIface = outInner.Addr().Interface()
		}
		fieldTypeUnmarshallerWithKeys, withFieldsOK := objectIface.(TypeUnmarshalCSVWithFields)
		for j, csvColumnContent := range line {

			if withFieldsOK {
				// Extra columns have no header to pass to the custom unmarshaler.
				if j >= len(headers) {
					continue
				}
				if err := fieldTypeUnmarshallerWithKeys.UnmarshalCSVWithFields(headers[j], csvColumnContent); err != nil {
					parseError := csv.ParseError{
						Line:   i + 2, //add 2 to account for the header & 0-indexing of arrays
						Column: j + 1,
						Err:    err,
					}
					if errHandler == nil || !errHandler(&parseError) {
						return &parseError
					}
				}

				continue
			}

			if fieldInfo, ok := csvHeadersLabels[j]; ok { // Position found accordingly to header name

				value := csvColumnContent
				if value == "" {
					value = fieldInfo.defaultValue
				}

				if err := setInnerField(&outInner, outInnerWasPointer, fieldInfo.IndexChain, value, fieldInfo.omitEmpty); err != nil { // Set field of struct
					parseError := &csv.ParseError{
						Line:   i + 2, //add 2 to account for the header & 0-indexing of arrays
						Column: j + 1,
						Err:    err,
					}

					if errHandler == nil || !errHandler(parseError) {
						return parseError
					}
				}
			}
		}

		handler.emit(outInner)
		return nil
	}

	for i := 0; ; i++ {
		line, err := decoder.GetCSVRow()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			if pe, ok := err.(*csv.ParseError); ok && handler.skipRow != nil && handler.skipRow(pe) {
				continue
			}
			return err
		}
		if pe := decode(i, line); pe != nil {
			if handler.skipRow == nil {
				return pe
			}
			pe.StartLine = pe.Line
			if !handler.skipRow(pe) {
				return pe
			}
		}
	}
}

func readEachWithoutHeaders(decoder SimpleDecoder, c interface{}) error {
	outValue, outType, err := getConcreteReflectValueAndType(c)
	if err != nil {
		return err
	}
	if err := ensureOutChannel(outValue); err != nil {
		return err
	}
	defer outValue.Close()

	outInnerWasPointer, outInnerType := getConcreteContainerInnerType(outType) // Get the concrete inner type (not pointer) (Container<"?">)
	if err := ensureOutInnerType(outInnerType); err != nil {
		return err
	}
	outInnerStructInfo := getStructInfo(outInnerType) // Get the inner struct info to get CSV annotations
	if outInnerStructInfo.Err != nil {
		return outInnerStructInfo.Err
	}
	if len(outInnerStructInfo.Fields) == 0 {
		return ErrNoStructTags
	}

	i := 0
	for {
		line, err := decoder.GetCSVRow()
		if err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		outInner := createNewOutInner(outInnerWasPointer, outInnerType)
		for j, csvColumnContent := range line {
			if j >= len(outInnerStructInfo.Fields) {
				break
			}
			fieldInfo := outInnerStructInfo.Fields[j]
			value := csvColumnContent
			if value == "" {
				value = fieldInfo.defaultValue
			}
			if err := setInnerField(&outInner, outInnerWasPointer, fieldInfo.IndexChain, value, fieldInfo.omitEmpty); err != nil { // Set field of struct
				return &csv.ParseError{
					Line:   i + 1,
					Column: j + 1,
					Err:    err,
				}
			}
		}
		outValue.Send(outInner)
		i++
	}
	return nil
}

func readToWithoutHeaders(decoder Decoder, out interface{}) error {
	outValue, outType, err := getConcreteReflectValueAndType(out) // Get the concrete type (not pointer) (Slice<?> or Array<?>)
	if err != nil {
		return err
	}
	if err := ensureOutType(outType); err != nil {
		return err
	}
	outInnerWasPointer, outInnerType := getConcreteContainerInnerType(outType) // Get the concrete inner type (not pointer) (Container<"?">)
	if err := ensureOutInnerType(outInnerType); err != nil {
		return err
	}
	csvRows, err := decoder.GetCSVRows() // Get the CSV csvRows
	if err != nil {
		return err
	}
	if len(csvRows) == 0 {
		return ErrEmptyCSVFile
	}
	if err := ensureOutCapacity(&outValue, len(csvRows)+1); err != nil { // Ensure the container is big enough to hold the CSV content
		return err
	}
	outInnerStructInfo := getStructInfo(outInnerType) // Get the inner struct info to get CSV annotations
	if outInnerStructInfo.Err != nil {
		return outInnerStructInfo.Err
	}
	if len(outInnerStructInfo.Fields) == 0 {
		return ErrNoStructTags
	}

	for i, csvRow := range csvRows {
		outInner := createNewOutInner(outInnerWasPointer, outInnerType)
		for j, csvColumnContent := range csvRow {
			if j >= len(outInnerStructInfo.Fields) {
				break
			}
			fieldInfo := outInnerStructInfo.Fields[j]
			value := csvColumnContent
			if value == "" {
				value = fieldInfo.defaultValue
			}
			if err := setInnerField(&outInner, outInnerWasPointer, fieldInfo.IndexChain, value, fieldInfo.omitEmpty); err != nil { // Set field of struct
				return &csv.ParseError{
					Line:   i + 1,
					Column: j + 1,
					Err:    err,
				}
			}
		}
		outValue.Index(i).Set(outInner)
	}

	return nil
}

func ensureOutChannel(out reflect.Value) error {
	if out.Kind() != reflect.Chan || out.Type().ChanDir() == reflect.RecvDir {
		return fmt.Errorf("cannot use %s, only send-capable channels supported", out.Type())
	}
	if out.IsNil() {
		return fmt.Errorf("%w: %s", ErrNilValue, out.Type())
	}
	return nil
}

// Check if the outType is an array or a slice
func ensureOutType(outType reflect.Type) error {
	switch outType.Kind() {
	case reflect.Slice, reflect.Array:
		return nil
	}
	return fmt.Errorf("cannot use " + outType.String() + ", only slice or array supported")
}

// Check if the outInnerType is of type struct
func ensureOutInnerType(outInnerType reflect.Type) error {
	switch outInnerType.Kind() {
	case reflect.Struct:
		return nil
	}
	return fmt.Errorf("cannot use " + outInnerType.String() + ", only struct supported")
}

func ensureOutCapacity(out *reflect.Value, csvLen int) error {
	switch out.Kind() {
	case reflect.Array:
		if out.Len() < csvLen-1 { // Array is not big enough to hold the CSV content (arrays are not addressable)
			return fmt.Errorf("array capacity problem: cannot store %d %s in %s", csvLen-1, out.Type().Elem().String(), out.Type().String())
		}
	case reflect.Slice:
		if !out.CanAddr() && out.Len() < csvLen-1 { // Slice is not big enough tho hold the CSV content and is not addressable
			return fmt.Errorf("slice capacity problem and is not addressable (did you forget &?)")
		} else if out.CanAddr() && out.Len() < csvLen-1 {
			out.Set(reflect.MakeSlice(out.Type(), csvLen-1, csvLen-1)) // Slice is not big enough, so grows it
		} else if out.CanAddr() && out.Len() > csvLen-1 {
			zero := reflect.Zero(out.Type().Elem())
			for i := csvLen - 1; i < out.Len(); i++ {
				out.Index(i).Set(zero)
			}
			out.SetLen(csvLen - 1)
		}
	}
	return nil
}

func getCSVFieldPosition(key string, structInfo *structInfo, curHeaderCount int) *fieldInfo {
	matchedFieldCount := 0
	for _, field := range structInfo.Fields {
		if field.matchesKey(key) {
			if matchedFieldCount >= curHeaderCount {
				return &field
			}
			matchedFieldCount++
		}
	}
	return nil
}

func createNewOutInner(outInnerWasPointer bool, outInnerType reflect.Type) reflect.Value {
	if outInnerWasPointer {
		return reflect.New(outInnerType)
	}
	return reflect.New(outInnerType).Elem()
}

func setInnerField(outInner *reflect.Value, outInnerWasPointer bool, index []int, value string, omitEmpty bool) error {
	oi := *outInner
	if outInnerWasPointer {
		// initialize nil pointer
		if oi.IsNil() {
			// Allocate the traversal path independently of leaf omitempty rules.
			oi.Set(reflect.New(oi.Type().Elem()))
		}
		oi = outInner.Elem()
	}

	if oi.Kind() == reflect.Slice || oi.Kind() == reflect.Array {
		i := index[0]

		// arrays cannot grow, ignore columns past the end like encoding/json does
		if oi.Kind() == reflect.Array && i >= oi.Len() {
			return nil
		}

		// grow slice when needed
		if i >= oi.Cap() {
			newcap := oi.Cap() + oi.Cap()/2
			if newcap < 4 {
				newcap = 4
			}
			if newcap < i+1 {
				newcap = i + 1
			}
			newoi := reflect.MakeSlice(oi.Type(), oi.Len(), newcap)
			reflect.Copy(newoi, oi)
			oi.Set(newoi)
		}
		if i >= oi.Len() {
			oi.SetLen(i + 1)
		}

		item := oi.Index(i)
		if len(index) > 1 {
			return setInnerField(&item, false, index[1:], value, omitEmpty)
		}
		return setField(item, value, omitEmpty)
	}

	// because pointers can be nil need to recurse one index at a time and perform nil check
	if len(index) > 1 {
		nextField := oi.Field(index[0])
		return setInnerField(&nextField, nextField.Kind() == reflect.Ptr, index[1:], value, omitEmpty)
	}
	return setField(oi.FieldByIndex(index), value, omitEmpty)
}
