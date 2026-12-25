package run

import (
	"encoding/json"
	stderrors "errors"
	"fmt"
	"io"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

// The exchange between `aconiq serve` and the child process it computes a run
// or an estimate in: one ChildRequest on the child's stdin, one ChildResponse
// on its stdout. The child's log stays on stderr and is not part of it.
//
// Both ends are normally one and the same executable, but a server keeps
// running when the file it was started from is replaced. A request field the
// child does not know is therefore refused, never dropped, because a run
// computed without it would not be the run that was asked for.

// ChildFlag is the flag of `aconiq run` that makes it the child of the exchange.
const ChildFlag = "child"

// ChildRequest is what the server asks of the child.
type ChildRequest struct {
	Run Request `json:"run"`

	// Estimate asks what the run would cost in time, instead of running it.
	Estimate bool `json:"estimate"`
}

// ChildResponse is the child's answer. Exactly one field is set. A child that
// was killed or panicked leaves none, and how its process ended is then all
// there is to go by.
type ChildResponse struct {
	Result *Result `json:"result,omitempty"`

	// Estimate is a runestimate.Estimate, left encoded: the server hands it on
	// to its client as it is.
	Estimate json.RawMessage `json:"estimate,omitempty"`

	Error *ChildError `json:"error,omitempty"`
}

// ChildError is why a run or an estimate failed.
type ChildError struct {
	// Kind classifies the failure. It is empty for an error nothing
	// classified, which is an internal one.
	Kind domainerrors.Kind `json:"kind,omitempty"`

	// Message is the whole error text, as the command line prints it.
	Message string `json:"message"`
}

// NewChildError is err as the child reports it.
func NewChildError(err error) *ChildError {
	childErr := &ChildError{Message: err.Error()}

	var appErr *domainerrors.AppError
	if stderrors.As(err, &appErr) {
		childErr.Kind = appErr.Kind
	}

	return childErr
}

// IsUserError reports whether the child refused the request rather than failed
// at it, by the rule domainerrors.IsUserError applies.
func (e ChildError) IsUserError() bool {
	return domainerrors.IsUserError(domainerrors.New(e.Kind, "", e.Message, nil))
}

// DecodeChildRequest reads the one request on r.
func DecodeChildRequest(r io.Reader) (ChildRequest, error) {
	var request ChildRequest

	decoder := json.NewDecoder(r)
	decoder.DisallowUnknownFields()

	err := decodeOnly(decoder, &request)
	if err != nil {
		return ChildRequest{}, domainerrors.New(domainerrors.KindInternal, "run.DecodeChildRequest", "read the run request", err)
	}

	return request, nil
}

// DecodeChildResponse reads the one response on r. One that answers nothing, or
// more than one thing, is refused.
func DecodeChildResponse(r io.Reader) (ChildResponse, error) {
	var response ChildResponse

	err := decodeOnly(json.NewDecoder(r), &response)
	if err != nil {
		return ChildResponse{}, err
	}

	answers := 0

	for _, set := range []bool{response.Result != nil, len(response.Estimate) > 0, response.Error != nil} {
		if set {
			answers++
		}
	}

	if answers != 1 {
		return ChildResponse{}, fmt.Errorf("the response carries %d answers instead of one", answers)
	}

	return response, nil
}

// decodeOnly decodes the one JSON document of a stream. Anything after it is
// refused: it would mean something else writes to the stream too.
func decodeOnly(decoder *json.Decoder, target any) error {
	err := decoder.Decode(target)
	if err != nil {
		return fmt.Errorf("decode JSON document: %w", err)
	}

	_, err = decoder.Token()
	if !stderrors.Is(err, io.EOF) {
		return stderrors.New("more than one JSON document")
	}

	return nil
}
