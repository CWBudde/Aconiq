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
)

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
