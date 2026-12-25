package shared

import (
	"strings"
	"sync"

	"github.com/telark/telark/services/discovery/internal/constants"
)

var stringBuilderPool = sync.Pool{
	New: func() any {
		sb := &strings.Builder{}
		sb.Grow(constants.StringBuilderSize)
		return sb
	},
}

func GetStringBuilder() *strings.Builder {
	if sb, ok := stringBuilderPool.Get().(*strings.Builder); ok {
		return sb
	}
	return &strings.Builder{}
}

func PutStringBuilder(sb *strings.Builder) {
	sb.Reset()
	stringBuilderPool.Put(sb)
}

func ConcatWithColon(values ...string) string {
	return concatWithSeparator(constants.ColonSeparator, values...)
}

func concatWithSeparator(separator string, values ...string) string {
	if len(values) == constants.DefaultInitValue {
		return constants.EmptyString
	}

	if len(values) == constants.DefaultAddValue {
		return values[constants.DefaultInitValue]
	}

	if len(values) <= constants.SimpleConcatLimit {
		return strings.Join(values, separator)
	}

	estimatedSize := len(values[0])
	for i := constants.DefaultAddValue; i < len(values); i++ {
		estimatedSize += len(separator) + len(values[i])
	}

	sb := GetStringBuilder()
	defer PutStringBuilder(sb)
	sb.Grow(estimatedSize)

	for i, value := range values {
		if i > constants.DefaultInitValue {
			_, _ = sb.WriteString(separator)
		}
		_, _ = sb.WriteString(value)
	}
	return sb.String()
}
