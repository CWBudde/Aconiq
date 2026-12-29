package errors_test

import (
	stderrors "errors"
	"fmt"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

var errCondition = stderrors.New("a condition")

// A mark is found behind the error's own chain, and changes neither its text
// nor its classification.
func TestMarkAddsAConditionAndNothingElse(t *testing.T) {
	t.Parallel()

	plain := fmt.Errorf("read: %w", errSentinel)
	user := domainerrors.New(domainerrors.KindUserInput, "cli.op", "in its own words", nil)

	for _, err := range []error{plain, user, domainerrors.New(domainerrors.KindInternal, "op", "msg", plain)} {
		marked := fmt.Errorf("outer: %w", domainerrors.Mark(err, errCondition))

		if got, want := marked.Error(), "outer: "+err.Error(); got != want {
			t.Errorf("text = %q, want %q", got, want)
		}

		if !stderrors.Is(marked, errCondition) || !stderrors.Is(marked, err) {
			t.Errorf("%v: errors.Is misses the condition or the error itself", marked)
		}

		if got, want := domainerrors.IsUserError(marked), domainerrors.IsUserError(err); got != want {
			t.Errorf("%v: IsUserError = %t, want %t", marked, got, want)
		}
	}

	if stderrors.Is(plain, errCondition) {
		t.Error("marking an error changed the error")
	}
}

// The API answers with the outermost AppError's message, kind and operation.
func TestMarkedCauseLeavesTheAppErrorFirst(t *testing.T) {
	t.Parallel()

	cause := domainerrors.New(domainerrors.KindInternal, "inner", "cause", nil)
	outer := domainerrors.New(domainerrors.KindNotFound, "outer", "missing", nil)

	var appErr *domainerrors.AppError
	if !stderrors.As(domainerrors.Mark(outer, cause), &appErr) || appErr != outer {
		t.Fatalf("errors.As found %v, want the marked error's own AppError", appErr)
	}
}

// WithKind classifies what nothing has classified, and only that.
func TestWithKindLeavesAnEarlierClassification(t *testing.T) {
	t.Parallel()

	plain := fmt.Errorf("read: %w", errSentinel)

	got := domainerrors.WithKind(domainerrors.KindUserInput, "op", plain)
	if got.Error() != plain.Error() || !stderrors.Is(got, errSentinel) || !domainerrors.IsUserError(got) {
		t.Errorf("a plain error became %v (user error %t)", got, domainerrors.IsUserError(got))
	}

	internal := domainerrors.New(domainerrors.KindInternal, "op", "msg", nil)
	if domainerrors.IsUserError(domainerrors.WithKind(domainerrors.KindUserInput, "op", internal)) {
		t.Error("an internal error was classified again")
	}
}
