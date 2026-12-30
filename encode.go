package gocsv

import (
	"errors"
	"fmt"
	"io"
	"reflect"
)

var (
	ErrChannelIsClosed = errors.New("channel is closed")
)

type encoder struct {
	out io.Writer
}

func newEncoder(out io.Writer) *encoder {
	return &encoder{out}
}

func writeFromChan(writer CSVWriter, c <-chan interface{}, omitHeaders bool) error {
	first, ok := <-c
	if !ok {
		return ErrChannelIsClosed
	}
	return writeDynamicRows(writer, omitHeaders, "channel", reflect.ValueOf(first), func() (reflect.Value, bool) {
		value, ok := <-c
		return reflect.ValueOf(value), ok
	})
}

func rowStructType(row reflect.Value) (reflect.Type, error) {
	if !row.IsValid() {
		return nil, errors.New("cannot use nil, only struct supported")
	}
	t := row.Type()
	if t.Kind() == reflect.Ptr {
		t = t.Elem()
	}
	return t, ensureInInnerType(t)
}

// The first row supplies the column names and order for all later rows.
func writeDynamicRows(writer CSVWriter, omitHeaders bool, source string, first reflect.Value, next func() (reflect.Value, bool)) error {
	inType, err := rowStructType(first)
	if err != nil {
		return err
	}
	inInnerStructInfo := getStructInfo(inType) // Get the inner struct info to get CSV annotations
	if inInnerStructInfo.Err != nil {
		return inInnerStructInfo.Err
	}
	csvHeadersLabels := make([]string, len(inInnerStructInfo.Fields))
	for i, fieldInfo := range inInnerStructInfo.Fields { // Used to write the header (first line) in CSV
		csvHeadersLabels[i] = fieldInfo.getFirstKey()
	}
	if !omitHeaders {
		if err := writer.Write(csvHeadersLabels); err != nil {
			return err
		}
	}
	row := make([]string, len(csvHeadersLabels))
	for val, ok := first, true; ok; val, ok = next() {
		valType, err := rowStructType(val)
		if err != nil {
			return err
		}
		info := inInnerStructInfo
		if valType != inType {
			info = getStructInfo(valType)
			if info.Err != nil {
				return info.Err
			}
			if len(info.Fields) != len(csvHeadersLabels) {
				return fmt.Errorf("cannot marshal %s row of type %v: got %d columns, want %d", source, valType, len(info.Fields), len(csvHeadersLabels))
			}
			for i, field := range info.Fields {
				if name := field.getFirstKey(); name != csvHeadersLabels[i] {
					return fmt.Errorf("cannot marshal %s row of type %v: column %d is %q, want %q", source, valType, i+1, name, csvHeadersLabels[i])
				}
			}
		}
		val = addressableRow(val)
		isPointer := val.Kind() == reflect.Ptr
		if isPointer && val.IsNil() {
			// A nil row is a placeholder, not a row of empty values: it keeps the
			// record it has always written, one empty field per column.
			if err := writeEmptyRecord(writer, len(info.Fields)); err != nil {
				return err
			}
			continue
		}
		for j, field := range info.Fields {
			value, err := getInnerField(val, isPointer, field.IndexChain)
			if err != nil {
				return err
			}
			row[j] = value
		}
		if err := writer.Write(row); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

// Rows from value arrays, channels and interface containers may need a
// copy so their fields can use pointer-receiver marshal methods.
func addressableRow(row reflect.Value) reflect.Value {
	if row.Kind() != reflect.Struct || row.CanAddr() {
		return row
	}
	addressable := reflect.New(row.Type()).Elem()
	addressable.Set(row)
	return addressable
}

func writeTo(writer CSVWriter, in interface{}, omitHeaders bool) error {
	inValue, inType, err := getConcreteReflectValueAndType(in) // Get the concrete type (not pointer) (Slice<?> or Array<?>)
	if err != nil {
		return err
	}
	if err := ensureInType(inType); err != nil {
		return err
	}
	if inType.Elem().Kind() == reflect.Interface && inValue.Len() > 0 {
		i := 0
		next := func() (reflect.Value, bool) {
			if i == inValue.Len() {
				return reflect.Value{}, false
			}
			row := inValue.Index(i).Elem()
			i++
			return row, true
		}
		first, _ := next()
		return writeDynamicRows(writer, omitHeaders, inType.Kind().String(), first, next)
	}
	inInnerWasPointer, inInnerType := getConcreteContainerInnerType(inType) // Get the concrete inner type (not pointer) (Container<"?">)
	if err := ensureInInnerType(inInnerType); err != nil {
		return err
	}
	inInnerStructInfo := getStructInfo(inInnerType) // Get the inner struct info to get CSV annotations
	if inInnerStructInfo.Err != nil {
		return inInnerStructInfo.Err
	}
	csvHeadersLabels := make([]string, len(inInnerStructInfo.Fields))
	for i, fieldInfo := range inInnerStructInfo.Fields { // Used to write the header (first line) in CSV
		csvHeadersLabels[i] = fieldInfo.getFirstKey()
	}
	if !omitHeaders {
		if err := writer.Write(csvHeadersLabels); err != nil {
			return err
		}
	}
	inLen := inValue.Len()
	for i := 0; i < inLen; i++ { // Iterate over container rows
		row := addressableRow(inValue.Index(i))
		if inInnerWasPointer && row.IsNil() {
			// A nil row is a placeholder, not a row of empty values: it keeps the
			// record it has always written, one empty field per column.
			if err := writeEmptyRecord(writer, len(inInnerStructInfo.Fields)); err != nil {
				return err
			}
			continue
		}
		for j, fieldInfo := range inInnerStructInfo.Fields {
			csvHeadersLabels[j] = ""
			inInnerFieldValue, err := getInnerField(row, inInnerWasPointer, fieldInfo.IndexChain) // Get the correct field header <-> position
			if err != nil {
				return err
			}
			csvHeadersLabels[j] = inInnerFieldValue
		}
		if err := writer.Write(csvHeadersLabels); err != nil {
			return err
		}
	}
	writer.Flush()
	return writer.Error()
}

// Check if the inType is an array or a slice
func ensureInType(outType reflect.Type) error {
	switch outType.Kind() {
	case reflect.Slice:
		fallthrough
	case reflect.Array:
		return nil
	}
	return fmt.Errorf("cannot use " + outType.String() + ", only slice or array supported")
}

// Check if the inInnerType is of type struct
func ensureInInnerType(outInnerType reflect.Type) error {
	switch outInnerType.Kind() {
	case reflect.Struct:
		return nil
	}
	return fmt.Errorf("cannot use " + outInnerType.String() + ", only struct supported")
}

func getInnerField(outInner reflect.Value, outInnerWasPointer bool, index []int) (string, error) {
	oi := outInner
	if outInnerWasPointer {
		if oi.IsNil() {
			return "", nil
		}
		oi = outInner.Elem()
	}

	if oi.Kind() == reflect.Slice || oi.Kind() == reflect.Array {
		i := index[0]

		if i >= oi.Len() {
			return "", nil
		}

		item := oi.Index(i)
		if len(index) > 1 {
			return getInnerField(item, false, index[1:])
		}
		return getFieldAsString(item)
	}

	// because pointers can be nil need to recurse one index at a time and perform nil check
	if len(index) > 1 {
		nextField := oi.Field(index[0])
		return getInnerField(nextField, nextField.Kind() == reflect.Ptr, index[1:])
	}
	return getFieldAsString(oi.FieldByIndex(index))
}
