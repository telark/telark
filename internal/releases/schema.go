package releases

import (
	"encoding/hex"
	"reflect"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/kubernetes/scheme"
)

// HideKey stands in for a key someone chose. It is the same in every record, so changes of one field still match.
func HideKey(hashKey []byte, name string) string {
	return hiddenMark + hex.EncodeToString(mac(hashKey, domainKey, []byte(name))[:hiddenBytes])
}

// Of a kind client-go does not know, only the metadata has known field names.
func typeOf(u *unstructured.Unstructured) reflect.Type {
	known, err := scheme.Scheme.New(u.GroupVersionKind())
	if err != nil {
		return reflect.TypeFor[metav1.PartialObjectMetadata]()
	}
	return reflect.TypeOf(known)
}

// fieldOf returns the type below key, and whether Kubernetes named the key rather than a person.
func fieldOf(t reflect.Type, key string) (reflect.Type, bool) {
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch {
	case t == nil:
		return nil, false
	case t.Kind() == reflect.Map:
		return t.Elem(), false
	case t.Kind() == reflect.Slice:
		return t.Elem(), strings.HasPrefix(key, pathOpen)
	case t.Kind() == reflect.Struct:
		return jsonField(t, key)
	default:
		return nil, false
	}
}

func jsonField(t reflect.Type, key string) (reflect.Type, bool) {
	for i := range t.NumField() {
		f := t.Field(i)
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == key {
			return f.Type, true
		}
		if f.Anonymous && name == emptyString {
			if below, ok := fieldOf(f.Type, key); ok {
				return below, true
			}
		}
	}
	return nil, false
}
