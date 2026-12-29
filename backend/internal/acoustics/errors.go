package acoustics

import (
	"errors"
	"fmt"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
	"github.com/aconiq/backend/internal/geo"
)

// The inputs no standard computes a level for. They say what is missing and
// not whose fault it is: which exit code or HTTP status that makes is decided
// where the run is started.
//
// A standard whose message has words of its own keeps them and marks the error
// with the condition (domainerrors.Mark), so errors.Is finds it either way.
var (
	ErrNoSources          = errors.New("at least one source is required")
	ErrNoReceivers        = errors.New("at least one receiver is required")
	ErrReceiverIDRequired = errors.New("receiver id is required")
	ErrReceiverNotFinite  = errors.New("receiver is not finite")

	// ErrRefusedInput is a source, a building or a setting with a value the
	// kernel does not compute with: a negative speed, an unknown road class.
	ErrRefusedInput = errors.New("input the standard does not compute with")
)

// RefuseInput marks what a kernel's own check of its inputs returned as
// ErrRefusedInput, with its text unchanged.
func RefuseInput(err error) *domainerrors.MarkedError {
	return domainerrors.Mark(err, ErrRefusedInput)
}

// CheckReceiver refuses a receiver of a list that cannot be identified, or that
// sits nowhere.
func CheckReceiver(receiver geo.PointReceiver) error {
	if receiver.ID == "" {
		return ErrReceiverIDRequired
	}

	if !receiver.Point.IsFinite() {
		return domainerrors.Mark(fmt.Errorf("receiver %q coordinates are not finite", receiver.ID), ErrReceiverNotFinite)
	}

	return nil
}
