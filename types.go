package gocsv

import (
	"encoding"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"time"

	"encoding/json"
)

// --------------------------------------------------------------------------
// Conversion interfaces

var (
	marshalerType              = reflect.TypeOf(new(TypeMarshaller)).Elem()
	textMarshalerType          = reflect.TypeOf(new(encoding.TextMarshaler)).Elem()
	unmarshalerType            = reflect.TypeOf(new(TypeUnmarshaller)).Elem()
	unmarshalCSVWithFieldsType = reflect.TypeOf(new(TypeUnmarshalCSVWithFields)).Elem()
)

// TypeMarshaller is implemented by any value that has a MarshalCSV method
// This converter is used to convert the value to it string representation
type TypeMarshaller interface {
	MarshalCSV() (string, error)
}

// TypeUnmarshaller is implemented by any value that has an UnmarshalCSV method
// This converter is used to convert a string to your value representation of that string
type TypeUnmarshaller interface {
	UnmarshalCSV(string) error
}

// TypeUnmarshalCSVWithFields can be implemented on whole structs to allow for whole structures to customized internal vs one off fields
type TypeUnmarshalCSVWithFields interface {
	UnmarshalCSVWithFields(key, value string) error
}

// NoUnmarshalFuncError is the custom error type to be raised in case there is no unmarshal function defined on type
type NoUnmarshalFuncError struct {
	t reflect.Type
}

func (e NoUnmarshalFuncError) Error() string {
	return "No known conversion from string to " + e.t.Name() + ", it does not implement TypeUnmarshaller"
}

// NoMarshalFuncError is the custom error type to be raised in case there is no marshal function defined on type
type NoMarshalFuncError struct {
	ty reflect.Type
}

func (e NoMarshalFuncError) Error() string {
	return "No known conversion from " + e.ty.String() + " to string, " + e.ty.String() + " does not implement TypeMarshaller nor Stringer"
}

// --------------------------------------------------------------------------
// Conversion helpers

func toString(in interface{}) (string, error) {
	inValue := reflect.ValueOf(in)

	switch inValue.Kind() {
	case reflect.String:
		return inValue.String(), nil
	case reflect.Bool:
		b := inValue.Bool()
		if b {
			return "true", nil
		}
		return "false", nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return fmt.Sprintf("%v", inValue.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return fmt.Sprintf("%v", inValue.Uint()), nil
	case reflect.Float32:
		return strconv.FormatFloat(inValue.Float(), byte('f'), -1, 32), nil
	case reflect.Float64:
		return strconv.FormatFloat(inValue.Float(), byte('f'), -1, 64), nil
	}
	return "", fmt.Errorf("No known conversion from " + inValue.Type().String() + " to string")
}

func toBool(in interface{}) (bool, error) {
	inValue := reflect.ValueOf(in)

	switch inValue.Kind() {
	case reflect.String:
		s := inValue.String()
		s = strings.TrimSpace(s)
		if strings.EqualFold(s, "yes") {
			return true, nil
		} else if strings.EqualFold(s, "no") || s == "" {
			return false, nil
		} else {
			return strconv.ParseBool(s)
		}
	case reflect.Bool:
		return inValue.Bool(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i := inValue.Int()
		if i != 0 {
			return true, nil
		}
		return false, nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		i := inValue.Uint()
		if i != 0 {
			return true, nil
		}
		return false, nil
	case reflect.Float32, reflect.Float64:
		f := inValue.Float()
		if f != 0 {
			return true, nil
		}
		return false, nil
	}
	return false, fmt.Errorf("No known conversion from " + inValue.Type().String() + " to bool")
}

func toInt(in interface{}) (int64, error) {
	inValue := reflect.ValueOf(in)

	switch inValue.Kind() {
	case reflect.String:
		s := strings.TrimSpace(inValue.String())
		if s == "" {
			return 0, nil
		}
		if strings.ContainsAny(s, ".eE") {
			// Truncate a decimal such as "1.5e3" or ".5" as a number, keeping
			// every int64 bit. ParseFloat bounds the exponent first.
			_, err := strconv.ParseFloat(s, 64)
			if numErr, ok := err.(*strconv.NumError); ok && numErr.Err == strconv.ErrRange {
				return 0, &strconv.NumError{Func: "ParseInt", Num: s, Err: strconv.ErrRange}
			}
			if err == nil {
				if f, _, err := big.ParseFloat(s, 10, 64, big.ToZero); err == nil {
					i, _ := f.Int(nil)
					if !i.IsInt64() {
						return 0, &strconv.NumError{Func: "ParseInt", Num: s, Err: strconv.ErrRange}
					}
					return i.Int64(), nil
				}
			}
		}
		out := strings.SplitN(s, ".", 2)
		// base 10, not 0: a CSV field is data, not a Go literal
		return strconv.ParseInt(out[0], 10, 64)
	case reflect.Bool:
		if inValue.Bool() {
			return 1, nil
		}
		return 0, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return inValue.Int(), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return int64(inValue.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return int64(inValue.Float()), nil
	}
	return 0, fmt.Errorf("No known conversion from " + inValue.Type().String() + " to int")
}

func toUint(in interface{}) (uint64, error) {
	inValue := reflect.ValueOf(in)

	switch inValue.Kind() {
	case reflect.String:
		s := strings.TrimSpace(inValue.String())
		if s == "" {
			return 0, nil
		}

		// support the float input
		if strings.ContainsAny(s, ".eE") {
			// ParseFloat accepts hexadecimal literals and separators, even for zero.
			if strings.ContainsAny(s, "xX_") {
				return 0, &strconv.NumError{Func: "ParseUint", Num: s, Err: strconv.ErrSyntax}
			}
			parsed, err := strconv.ParseFloat(s, 64)
			if err != nil {
				return 0, err
			}
			if parsed == 0 {
				return 0, nil
			}
			// Retain all uint64 bits and truncate fractions without rounding up.
			f, _, err := big.ParseFloat(s, 10, 64, big.ToZero)
			if err != nil {
				return 0, err
			}
			if f.Sign() < 0 && f.MantExp(nil) <= 0 {
				return 0, nil
			}
			if f.Sign() < 0 || f.MantExp(nil) > 64 {
				return 0, &strconv.NumError{Func: "ParseUint", Num: s, Err: strconv.ErrRange}
			}
			u, _ := f.Uint64()
			return u, nil
		}
		// base 10, see toInt
		return strconv.ParseUint(s, 10, 64)
	case reflect.Bool:
		if inValue.Bool() {
			return 1, nil
		}
		return 0, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return uint64(inValue.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return inValue.Uint(), nil
	case reflect.Float32, reflect.Float64:
		return uint64(inValue.Float()), nil
	}
	return 0, fmt.Errorf("No known conversion from " + inValue.Type().String() + " to uint")
}

func toFloat(in interface{}) (float64, error) {
	return toFloatBits(in, 64)
}

// toFloatBits converts in to a float that fits in bitSize (32 or 64) bits.
// Parsing a string at the field's own size matters at the edges: strconv
// prints math.MaxFloat32 as 3.4028235e+38, which reads back as MaxFloat32 at
// 32 bits but is out of range once parsed as a float64 and checked against
// the float32 limit.
func toFloatBits(in interface{}, bitSize int) (float64, error) {
	inValue := reflect.ValueOf(in)

	switch inValue.Kind() {
	case reflect.String:
		s := strings.TrimSpace(inValue.String())
		if s == "" {
			return 0, nil
		}
		s = strings.Replace(s, ",", ".", -1)
		return strconv.ParseFloat(s, bitSize)
	case reflect.Bool:
		if inValue.Bool() {
			return 1, nil
		}
		return 0, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(inValue.Int()), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(inValue.Uint()), nil
	case reflect.Float32, reflect.Float64:
		return inValue.Float(), nil
	}
	return 0, fmt.Errorf("No known conversion from " + inValue.Type().String() + " to float")
}

// isOnlyTextUnmarshaler reports whether t decodes through UnmarshalText, which
// for types like time.Time rejects an empty string. A TypeUnmarshaller decides
// for itself what an empty cell means.
func isOnlyTextUnmarshaler(t reflect.Type) bool {
	return t.Implements(reflect.TypeOf((*encoding.TextUnmarshaler)(nil)).Elem()) &&
		!t.Implements(reflect.TypeOf((*TypeUnmarshaller)(nil)).Elem())
}

// builtinKind returns the kind of an unnamed builtin type, and Invalid for
// named types so they try their (un)marshal methods first. Avoids boxing
// the field through Interface() for every cell.
func builtinKind(field reflect.Value) reflect.Kind {
	if field.Type().PkgPath() != "" {
		return reflect.Invalid
	}
	return field.Kind()
}

var durationType = reflect.TypeOf(time.Duration(0))

func setField(field reflect.Value, value string, omitEmpty bool) error {
	if !field.IsValid() {
		return fmt.Errorf("cannot set invalid reflect.Value")
	}
	if field.Kind() == reflect.Ptr {
		if omitEmpty && value == "" {
			return nil
		}
		if value == "" && (field.Type().Elem() == reflect.TypeOf(false) || isOnlyTextUnmarshaler(field.Type())) {
			field.SetZero()
			return nil
		}
		if field.IsNil() {
			if !field.CanSet() {
				return fmt.Errorf("cannot set field of type %s", field.Type())
			}
			field.Set(reflect.New(field.Type().Elem()))
		}
		field = field.Elem()
	}

	if !field.CanInterface() {
		return fmt.Errorf("cannot access field of type %s", field.Type())
	}
	if !field.CanSet() {
		return fmt.Errorf("cannot set field of type %s", field.Type())
	}

	if field.Kind() == reflect.Interface && field.Type().NumMethod() == 0 {
		if omitEmpty && value == "" {
			return nil
		}
		field.Set(reflect.ValueOf(value))
		return nil
	}

	switch builtinKind(field) {
	case reflect.String:
		s, err := toString(value)
		if err != nil {
			return err
		}
		field.SetString(s)
	case reflect.Bool:
		b, err := toBool(value)
		if err != nil {
			return err
		}
		field.SetBool(b)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i, err := toInt(value)
		if err != nil {
			return err
		}
		if field.OverflowInt(i) {
			return &strconv.NumError{Func: "ParseInt", Num: value, Err: strconv.ErrRange}
		}
		field.SetInt(i)
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		ui, err := toUint(value)
		if err != nil {
			return err
		}
		if field.OverflowUint(ui) {
			return &strconv.NumError{Func: "ParseUint", Num: value, Err: strconv.ErrRange}
		}
		field.SetUint(ui)
	case reflect.Float32, reflect.Float64:
		f, err := toFloatBits(value, field.Type().Bits())
		if err != nil {
			return err
		}
		if field.OverflowFloat(f) {
			return &strconv.NumError{Func: "ParseFloat", Num: value, Err: strconv.ErrRange}
		}
		field.SetFloat(f)
	default:
		// Not a native type, check for unmarshal method
		if err := unmarshall(field, value); err != nil {
			if err != errNoUnmarshalMethod {
				return err
			}
			// A time.Duration is written with its String method, e.g. 1m30s. A number without
			// a unit is still read as nanoseconds below.
			if field.Type() == durationType {
				s := strings.TrimSpace(value)
				d, err := time.ParseDuration(s)
				if err == nil {
					field.SetInt(int64(d))
					return nil
				}
				// toInt accepts the prefix before a dot in malformed input.
				// Only fall back to nanoseconds for a unitless decimal.
				if strings.ContainsAny(s, ".eE") {
					n, numErr := strconv.ParseFloat(s, 64)
					if errors.Is(numErr, strconv.ErrSyntax) || strings.ContainsAny(s, "xX_") {
						return err
					}
					// A very small exponent can underflow before big.ParseFloat
					// can represent it. It still truncates to zero nanoseconds.
					if n == 0 {
						field.SetInt(0)
						return nil
					}
				}
			}
			// Could not unmarshal, check for kind, e.g. renamed type from basic type
			switch field.Kind() {
			case reflect.String:
				s, err := toString(value)
				if err != nil {
					return err
				}
				field.SetString(s)
			case reflect.Bool:
				b, err := toBool(value)
				if err != nil {
					return err
				}
				field.SetBool(b)
			case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
				i, err := toInt(value)
				if err != nil {
					return err
				}
				if field.OverflowInt(i) {
					return &strconv.NumError{Func: "ParseInt", Num: value, Err: strconv.ErrRange}
				}
				field.SetInt(i)
			case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
				ui, err := toUint(value)
				if err != nil {
					return err
				}
				if field.OverflowUint(ui) {
					return &strconv.NumError{Func: "ParseUint", Num: value, Err: strconv.ErrRange}
				}
				field.SetUint(ui)
			case reflect.Float32, reflect.Float64:
				f, err := toFloatBits(value, field.Type().Bits())
				if err != nil {
					return err
				}
				if field.OverflowFloat(f) {
					return &strconv.NumError{Func: "ParseFloat", Num: value, Err: strconv.ErrRange}
				}
				field.SetFloat(f)
			case reflect.Slice, reflect.Array, reflect.Struct:
				if value == "" {
					return nil
				}

				err := json.Unmarshal([]byte(value), field.Addr().Interface())
				if err != nil {
					return err
				}
			default:
				return NoUnmarshalFuncError{field.Type()}
			}
		} else {
			return nil
		}
	}
	return nil
}

func getFieldAsString(field reflect.Value) (str string, err error) {
	switch field.Kind() {
	case reflect.Interface, reflect.Ptr:
		if field.IsNil() {
			return "", nil
		}
		return getFieldAsString(field.Elem())
	default:
		// Check if field is go native type
		switch builtinKind(field) {
		case reflect.String:
			return field.String(), nil
		case reflect.Bool:
			if field.Bool() {
				return "true", nil
			} else {
				return "false", nil
			}
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return strconv.FormatInt(field.Int(), 10), nil
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			return strconv.FormatUint(field.Uint(), 10), nil
		case reflect.Float32:
			str, err = toString(float32(field.Float()))
			if err != nil {
				return str, err
			}
		case reflect.Float64:
			str, err = toString(field.Float())
			if err != nil {
				return str, err
			}
		default:
			// Not a native type, check for marshal method
			var ok bool
			str, ok, err = marshall(field)
			if err != nil {
				return str, err
			}
			if !ok {
				// If not marshal method, is field compatible with/renamed from native type
				switch field.Kind() {
				case reflect.String:
					return field.String(), nil
				case reflect.Bool:
					str, err = toString(field.Bool())
					if err != nil {
						return str, err
					}
				case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
					return strconv.FormatInt(field.Int(), 10), nil
				case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
					return strconv.FormatUint(field.Uint(), 10), nil
				case reflect.Float32:
					str, err = toString(float32(field.Float()))
					if err != nil {
						return str, err
					}
				case reflect.Float64:
					str, err = toString(field.Float())
					if err != nil {
						return str, err
					}
				case reflect.Slice:
					fallthrough
				case reflect.Array:
					value := field.Interface()
					if field.CanAddr() {
						value = field.Addr().Interface()
					}
					b, err := json.Marshal(value)
					if err != nil {
						return str, err
					}

					str = string(b)
				}
			} else {
				return str, nil
			}
		}
	}
	return str, nil
}

// --------------------------------------------------------------------------
// Un/serializations helpers

func canMarshal(t reflect.Type) bool {
	// Struct that implements any of the text or CSV marshaling interfaces
	if t.Implements(marshalerType) ||
		t.Implements(textMarshalerType) ||
		t.Implements(unmarshalerType) ||
		t.Implements(unmarshalCSVWithFieldsType) {
		return true
	}

	// Pointer to a struct that implements any of the text or CSV marshaling interfaces
	t = reflect.PtrTo(t)
	if t.Implements(marshalerType) ||
		t.Implements(textMarshalerType) ||
		t.Implements(unmarshalerType) ||
		t.Implements(unmarshalCSVWithFieldsType) {
		return true
	}
	return false
}

// A converter can itself return NoUnmarshalFuncError from a nested decode.
// Only a failed method lookup should trigger the fallback by kind.
var errNoUnmarshalMethod = errors.New("no unmarshal method")

func unmarshall(field reflect.Value, value string) error {
	dupField := field
	unMarshallIt := func(finalField reflect.Value) error {
		if finalField.CanInterface() {
			fieldIface := finalField.Interface()

			fieldTypeUnmarshaller, ok := fieldIface.(TypeUnmarshaller)
			if ok {
				return fieldTypeUnmarshaller.UnmarshalCSV(value)
			}

			// Otherwise try to use TextUnmarshaler
			fieldTextUnmarshaler, ok := fieldIface.(encoding.TextUnmarshaler)
			if ok {
				return fieldTextUnmarshaler.UnmarshalText([]byte(value))
			}
		}

		return errNoUnmarshalMethod
	}
	for dupField.Kind() == reflect.Interface || dupField.Kind() == reflect.Ptr {
		if dupField.IsNil() {
			dupField = reflect.New(field.Type().Elem())
			field.Set(dupField)
			return unMarshallIt(dupField)
		}
		dupField = dupField.Elem()
	}
	if dupField.CanAddr() {
		return unMarshallIt(dupField.Addr())
	}
	return errNoUnmarshalMethod
}

func marshall(field reflect.Value) (value string, ok bool, err error) {
	dupField := field
	marshallIt := func(finalField reflect.Value) (string, bool, error) {
		if finalField.CanInterface() {
			fieldIface := finalField.Interface()

			// Use TypeMarshaller when possible
			fieldTypeMarhaller, ok := fieldIface.(TypeMarshaller)
			if ok {
				value, err := fieldTypeMarhaller.MarshalCSV()
				return value, true, err
			}

			// Otherwise try to use TextMarshaller
			fieldTextMarshaler, ok := fieldIface.(encoding.TextMarshaler)
			if ok {
				text, err := fieldTextMarshaler.MarshalText()
				return string(text), true, err
			}

			// Otherwise try to use Stringer
			fieldStringer, ok := fieldIface.(fmt.Stringer)
			if ok {
				return fieldStringer.String(), true, nil
			}
		}

		return value, false, nil
	}
	for dupField.Kind() == reflect.Interface || dupField.Kind() == reflect.Ptr {
		if dupField.IsNil() {
			return value, true, nil
		}
		dupField = dupField.Elem()
	}
	if dupField.CanAddr() {
		dupField = dupField.Addr()
	}
	return marshallIt(dupField)
}
