package shared

import (
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/telark/telark/internal/api/constants"
)

func MapToJSONPayload(input any) map[string]any {
	if input == nil {
		return nil
	}

	value := reflect.ValueOf(input)
	if value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil
		}
		value = value.Elem()
	}

	result := make(map[string]any)
	if value.Kind() != reflect.Struct {
		return result
	}

	typeOfInput := value.Type()
	for i := range value.NumField() {
		field := value.Field(i)
		fieldType := typeOfInput.Field(i)

		key, omitEmpty := parseJSONTag(fieldType.Tag.Get("json"))
		if key == "-" {
			continue
		}

		if omitEmpty && isZeroValue(field) {
			continue
		}

		if fieldValue := processFieldValue(field); fieldValue != nil {
			result[key] = fieldValue
		}
	}

	return result
}

func parseJSONTag(tag string) (string, bool) {
	if tag == constants.EmptyString {
		return constants.EmptyString, false
	}

	parts := strings.Split(tag, ",")
	omitEmpty := slices.ContainsFunc(parts[constants.SingleItem:], func(part string) bool {
		return strings.TrimSpace(part) == constants.OmitEmpty
	})
	return parts[constants.DefaultInitValue], omitEmpty
}

func isZeroValue(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Bool:
		return !v.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return v.Int() == constants.DefaultInitValue
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return v.Uint() == constants.DefaultInitValue
	case reflect.Float32, reflect.Float64:
		return v.Float() == constants.DefaultInitValue
	case reflect.String:
		return v.String() == constants.EmptyString
	case reflect.Slice, reflect.Map, reflect.Array:
		return v.Len() == constants.DefaultInitValue
	case reflect.Pointer, reflect.Interface:
		return v.IsNil()
	case reflect.Struct:
		return v.IsZero()
	default:
		return false
	}
}

func processFieldValue(field reflect.Value) any {
	if !field.CanInterface() {
		return nil
	}

	switch field.Kind() {
	case reflect.Struct:
		return MapToJSONPayload(field.Interface())
	case reflect.Slice, reflect.Array:
		return processSliceValue(field)
	case reflect.Map:
		return processMapValue(field)
	case reflect.Pointer:
		if field.IsNil() {
			return nil
		}
		return processFieldValue(field.Elem())
	case reflect.Interface:
		if field.IsNil() {
			return nil
		}
		return field.Interface()
	default:
		return field.Interface()
	}
}

func processSliceValue(field reflect.Value) any {
	length := field.Len()
	slice := make([]any, constants.DefaultInitValue, length)
	for i := range length {
		slice = append(slice, processFieldValue(field.Index(i)))
	}

	return slice
}

func processMapValue(field reflect.Value) any {
	result := make(map[string]any, field.Len())
	iter := field.MapRange()
	for iter.Next() {
		key := iter.Key()
		value := iter.Value()

		keyStr, ok := key.Interface().(string)
		if !ok {
			keyStr = fmt.Sprintf("%v", key.Interface())
		}

		result[keyStr] = processFieldValue(value)
	}

	return result
}
