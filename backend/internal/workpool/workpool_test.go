package workpool_test

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aconiq/backend/internal/workpool"
)

var workerCounts = []int{-1, 0, 1, 2, 3, 8, 64}

func plain[R any](compute workpool.Func[R]) func() workpool.Func[R] {
	return func() workpool.Func[R] { return compute }
}

func TestWalkReturnsEveryItemInOrder(t *testing.T) {
	t.Parallel()

	for _, total := range []int{0, 1, 2, 7, 64, 1000} {
		for _, workers := range workerCounts {
			var reports []int

			got, err := workpool.Walk(total, workers, plain(func(i int) (int, error) { return i * i, nil }),
				func(done, of int) {
					if of != total {
						t.Errorf("total %d reported as %d", total, of)
					}

					reports = append(reports, done)
				})
			if err != nil || len(got) != total || len(reports) != total {
				t.Fatalf("%d items on %d workers: %d results, %d reports, %v", total, workers, len(got), len(reports), err)
			}

			for i := range got {
				if got[i] != i*i || reports[i] != i+1 {
					t.Fatalf("%d items on %d workers: item %d is %d, report %d is %d", total, workers, i, got[i], i, reports[i])
				}
			}
		}
	}
}

// A serial walk reports its first bad item. The pool has to report the same one
// although a later one fails first: item 700 fails at once, while the worker
// that holds item 130 is still busy with the item before it and has not seen
// that 130 is bad. That worker must not give up because of 700.
func TestWalkReportsTheErrorTheSerialWalkWould(t *testing.T) {
	t.Parallel()

	bad := []int{130, 131, 420, 700, 999}

	for _, workers := range workerCounts {
		for range 10 {
			got, err := workpool.Walk(1000, workers, plain(func(i int) (int, error) {
				if i == 129 {
					time.Sleep(3 * time.Millisecond)
				}

				if slices.Contains(bad, i) {
					return 0, fmt.Errorf("item %d is bad", i)
				}

				return i, nil
			}), nil)
			if err == nil || err.Error() != "item 130 is bad" || got != nil {
				t.Fatalf("%d workers: %d results, error %v", workers, len(got), err)
			}
		}
	}
}

func TestWalkStopsSoonAfterAFailure(t *testing.T) {
	t.Parallel()

	var computed atomic.Int64

	_, err := workpool.Walk(100_000, 4, plain(func(i int) (int, error) {
		computed.Add(1)

		if i == 0 {
			return 0, errors.New("bad")
		}

		time.Sleep(10 * time.Microsecond)

		return i, nil
	}), nil)
	if err == nil || computed.Load() > 50_000 {
		t.Fatalf("computed %d items after the first failed: %v", computed.Load(), err)
	}
}

// Each worker gets a state of its own, and never more workers than asked for.
func TestWalkGivesEachWorkerItsOwnState(t *testing.T) {
	t.Parallel()

	var made atomic.Int64

	_, err := workpool.Walk(500, 3, func() workpool.Func[int] {
		made.Add(1)

		seen := 0 // the race detector watches this

		return func(int) (int, error) {
			seen++

			return seen, nil
		}
	}, nil)
	if err != nil || made.Load() != 3 {
		t.Fatalf("made %d worker states, want 3: %v", made.Load(), err)
	}
}

func TestWalkRaisesAWorkersPanicOnTheCaller(t *testing.T) {
	t.Parallel()

	for _, workers := range []int{1, 4} {
		func() {
			defer func() {
				if value := recover(); value == nil || !strings.Contains(fmt.Sprint(value), "boom") {
					t.Errorf("%d workers: recovered %v", workers, value)
				}
			}()

			_, err := workpool.Walk(100, workers, plain(func(i int) (int, error) {
				if i == 40 {
					panic("boom")
				}

				return i, nil
			}), nil)
			t.Errorf("%d workers: Walk returned %v", workers, err)
		}()
	}
}

// A panic is a failure like any other: the lowest bad item decides, whether it
// panics or returns an error, and whichever the pool meets first. The item before
// the lower one is slow, so on several workers the higher one fails first.
func TestWalkRanksAPanicByItsItem(t *testing.T) {
	t.Parallel()

	walk := func(workers, panicsAt, failsAt int) (outcome string) {
		defer func() {
			if value := recover(); value != nil {
				outcome, _, _ = strings.Cut(fmt.Sprint(value), "\n")
			}
		}()

		_, err := workpool.Walk(1000, workers, plain(func(i int) (int, error) {
			switch i {
			case 129:
				time.Sleep(3 * time.Millisecond)
			case panicsAt:
				panic("panic")
			case failsAt:
				return 0, errors.New("error")
			}

			return i, nil
		}), nil)

		return fmt.Sprint(err)
	}

	for _, workers := range workerCounts {
		for range 10 {
			if got := walk(workers, 700, 130); got != "error" {
				t.Fatalf("%d workers, error below the panic: %s", workers, got)
			}

			if got := walk(workers, 130, 700); got != "panic" {
				t.Fatalf("%d workers, panic below the error: %s", workers, got)
			}
		}
	}
}

// The value survives the trip from the worker, so a caller who recovers can
// still tell what it was.
func TestWalkKeepsThePanicsValue(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")

	defer func() {
		raised, ok := recover().(*workpool.PanicError)
		if !ok || raised.Value != any(boom) || !errors.Is(raised, boom) || !strings.Contains(string(raised.Stack), "workpool_test.go") {
			t.Errorf("recovered %v", raised)
		}
	}()

	_, err := workpool.Walk(100, 4, plain(func(int) (int, error) { panic(boom) }), nil)
	t.Errorf("Walk returned %v", err)
}

func TestResolve(t *testing.T) {
	t.Parallel()

	for requested, want := range map[int]int{1: 1, 7: 7, 0: workpool.DefaultWorkers(), -3: workpool.DefaultWorkers()} {
		if got := workpool.Resolve(requested); got != want {
			t.Errorf("Resolve(%d) = %d, want %d", requested, got, want)
		}
	}
}
