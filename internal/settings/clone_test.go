package settings

import (
	"reflect"
	"testing"
)

// fill gives every list, map and pointer under v something to share.
func fill(v reflect.Value) {
	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				fill(v.Field(i))
			}
		}
	case reflect.Pointer:
		v.Set(reflect.New(v.Type().Elem()))
		fill(v.Elem())
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fill(v.Index(0))
	case reflect.Map:
		e := reflect.New(v.Type().Elem()).Elem()
		fill(e)
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.Zero(v.Type().Key()), e)
	}
}

// shared are the paths at which a and b hold the same memory.
func shared(a, b reflect.Value, at string) (out []string) {
	switch a.Kind() {
	case reflect.Struct:
		for i := range a.NumField() {
			if f := a.Type().Field(i); f.IsExported() {
				out = append(out, shared(a.Field(i), b.Field(i), at+"."+f.Name)...)
			}
		}
	case reflect.Pointer, reflect.Slice, reflect.Map:
		if a.Pointer() == b.Pointer() {
			return []string{at}
		}
		switch a.Kind() {
		case reflect.Pointer:
			return shared(a.Elem(), b.Elem(), at)
		case reflect.Slice:
			return shared(a.Index(0), b.Index(0), at+"[]")
		}
		k := a.MapKeys()[0]
		return shared(a.MapIndex(k), b.MapIndex(k), at+"[]")
	}
	return out
}

// A clone is edited before the change is approved, so nothing of it may be
// the original's: a field added later fails here until Clone copies it.
func TestCloneSharesNothing(t *testing.T) {
	var s Settings
	fill(reflect.ValueOf(&s).Elem())
	c := s.Clone()
	if !reflect.DeepEqual(s, c) {
		t.Error("the clone differs")
	}
	for _, at := range shared(reflect.ValueOf(s), reflect.ValueOf(c), "Settings") {
		t.Errorf("%s is shared with the clone", at)
	}
}
