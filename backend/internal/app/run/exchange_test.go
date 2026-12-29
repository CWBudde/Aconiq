package run

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

// fillValue sets everything reachable in v to something other than its zero
// value, so a field added later is covered without anyone remembering to.
func fillValue(t *testing.T, v reflect.Value) {
	t.Helper()

	switch v.Kind() {
	case reflect.Struct:
		for i := range v.NumField() {
			fillValue(t, v.Field(i))
		}
	case reflect.String:
		v.SetString("x")
	case reflect.Bool:
		v.SetBool(true)
	case reflect.Int:
		v.SetInt(7)
	case reflect.Float64:
		v.SetFloat(0.1)
	case reflect.Slice:
		v.Set(reflect.MakeSlice(v.Type(), 1, 1))
		fillValue(t, v.Index(0))
	case reflect.Map:
		v.Set(reflect.MakeMap(v.Type()))
		v.SetMapIndex(reflect.ValueOf("k"), reflect.ValueOf("v"))
	default:
		t.Fatalf("no filler for %s", v.Type())
	}
}

// A request field that did not survive the exchange would be a run other than
// the one asked for. Only the cache directory stays behind, by design.
func TestChildRequestCarriesEveryRequestField(t *testing.T) {
	t.Parallel()

	var sent ChildRequest

	fillValue(t, reflect.ValueOf(&sent).Elem())

	encoded, err := json.Marshal(sent)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}

	got, err := DecodeChildRequest(strings.NewReader(string(encoded)))
	if err != nil {
		t.Fatalf("decode: %v", err)
	}

	sent.Run.CacheDir = ""

	if !reflect.DeepEqual(got, sent) {
		t.Fatalf("got %+v, want %+v", got, sent)
	}
}

func TestDecodeChildRequestRefusesWhatItDoesNotUnderstand(t *testing.T) {
	t.Parallel()

	for name, document := range map[string]string{
		"unknown field":   `{"run":{"a_later_option":true}}`,
		"second document": `{"run":{}} {"run":{}}`,
		"cut off":         `{"run":{`,
		"empty":           ``,
	} {
		_, err := DecodeChildRequest(strings.NewReader(document))
		if err == nil || domainerrors.IsUserError(err) {
			t.Errorf("%s: err = %v, want an internal error", name, err)
		}
	}
}

func TestDecodeChildResponseWantsOneAnswer(t *testing.T) {
	t.Parallel()

	for document, wantOK := range map[string]bool{
		`{"result":{"run_id":"r"}}`:                          true,
		`{"estimate":{"available":false}}`:                   true,
		`{"error":{"message":"m"}}`:                          true,
		`{"result":{"run_id":"r","a_later_field":1}}` + "\n": true,
		`{}`:                                    false,
		`{"result":{},"error":{"message":"m"}}`: false,
		`{"result":{}}{"level":"INFO"}`:         false,
		`{"level":"INFO","msg":"command started"}` + `{"result":{}}`: false,
	} {
		_, err := DecodeChildResponse(strings.NewReader(document))
		if (err == nil) != wantOK {
			t.Errorf("%s: err = %v, want ok %t", document, err, wantOK)
		}
	}
}

// The classification crosses the process boundary: what is the user's error in
// the child is the user's error in the server.
func TestChildErrorKeepsTheClassification(t *testing.T) {
	t.Parallel()

	for _, err := range []error{
		stderrors.New("plain"),
		fmt.Errorf("wrapped: %w", domainerrors.New(domainerrors.KindNotFound, "op", "no model", nil)),
		domainerrors.New(domainerrors.KindUserInput, "op", "m", nil),
		domainerrors.New(domainerrors.KindValidation, "op", "m", nil),
		domainerrors.New(domainerrors.KindInternal, "op", "m", nil),
	} {
		got := NewChildError(err)
		if got.Message != err.Error() || got.IsUserError() != domainerrors.IsUserError(err) {
			t.Errorf("%v became %+v (user error %t)", err, got, got.IsUserError())
		}
	}
}

// The server tells the conditions apart by what the child named. The names are
// what crosses, so each has to be its own.
func TestChildErrorKeepsTheCondition(t *testing.T) {
	t.Parallel()

	for _, want := range childConditions {
		sent, err := json.Marshal(NewChildError(domainerrors.Mark(stderrors.New("m"), want.err)))
		if err != nil {
			t.Fatalf("encode: %v", err)
		}

		var got ChildError

		err = json.Unmarshal(sent, &got)
		if err != nil {
			t.Fatalf("decode: %v", err)
		}

		if !stderrors.Is(got.Cause(), want.err) {
			t.Errorf("%s arrived as %v", sent, got.Cause())
		}
	}

	for _, unknown := range []ChildError{{}, {Condition: "a_later_condition"}} {
		if cause := unknown.Cause(); cause != nil {
			t.Errorf("%+v is %v", unknown, cause)
		}
	}
}
