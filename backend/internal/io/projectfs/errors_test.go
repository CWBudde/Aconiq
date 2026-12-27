package projectfs

import (
	"errors"
	"os"
	"testing"

	domainerrors "github.com/aconiq/backend/internal/domain/errors"
)

// The three not-found answers of the store share a kind and are told apart by
// the condition they are marked with.
func TestStoreSaysWhatTheProjectLacks(t *testing.T) {
	t.Parallel()

	bare, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	store, err := New(t.TempDir())
	if err != nil {
		t.Fatalf("new store: %v", err)
	}

	_, err = store.Init("Lacking", "EPSG:25832")
	if err != nil {
		t.Fatalf("init: %v", err)
	}

	_, loadErr := bare.Load()
	_, readErr := store.ReadModel()
	_, _, readHashErr := store.ReadModelWithHash()
	_, modelHashErr := store.ModelHash()
	_, terrainErr := store.TerrainHash()

	for name, tc := range map[string]struct{ err, want error }{
		"Load":              {loadErr, ErrNotInitialized},
		"ReadModel":         {readErr, ErrNoModel},
		"ReadModelWithHash": {readHashErr, ErrNoModel},
		"ModelHash":         {modelHashErr, ErrNoModel},
		"TerrainHash":       {terrainErr, ErrNoTerrain},
	} {
		for _, condition := range []error{ErrNotInitialized, ErrNoModel, ErrNoTerrain} {
			if got := errors.Is(tc.err, condition); got != errors.Is(tc.want, condition) {
				t.Errorf("%s: %v: errors.Is(%q) = %t", name, tc.err, condition, got)
			}
		}

		var appErr *domainerrors.AppError
		if !errors.As(tc.err, &appErr) || appErr.Kind != domainerrors.KindNotFound {
			t.Errorf("%s: %v is no not-found AppError", name, tc.err)
		}

		if !errors.Is(tc.err, os.ErrNotExist) {
			t.Errorf("%s: %v lost its cause", name, tc.err)
		}
	}
}
