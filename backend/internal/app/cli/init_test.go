package cli

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/aconiq/backend/internal/geo"
)

func TestInitRefusesTextThatIsNoCRS(t *testing.T) {
	t.Parallel()

	for _, crs := range []string{"garbage", "EPSG:abc", "EPSG:0", "EPSG:-25832", " "} {
		t.Run(crs, func(t *testing.T) {
			t.Parallel()

			projectDir := t.TempDir()

			stdout, stderr, code := runAconiqChild(t, "--project", projectDir, "init", "--crs", crs)
			if code != 2 {
				t.Fatalf("exit %d, want 2 for a user error\nstderr:\n%s", code, stderr)
			}

			if stdout != "" {
				t.Fatalf("a refused init wrote to stdout:\n%s", stdout)
			}

			entries, err := os.ReadDir(projectDir)
			if err != nil {
				t.Fatalf("read project dir: %v", err)
			}

			if len(entries) != 0 {
				t.Fatalf("a refused init left files behind: %v", entries)
			}
		})
	}
}

func TestInitWarnsOnAnEPSGCodeWithoutATransform(t *testing.T) {
	t.Parallel()

	stdout, stderr, code := runAconiqChild(t, "--project", t.TempDir(), "--json", "init", "--crs", "EPSG:102100")
	if code != 0 {
		t.Fatalf("exit %d\nstderr:\n%s", code, stderr)
	}

	document := assertOneJSONDocument(t, stdout)
	if document["crs"] != "EPSG:102100" {
		t.Fatalf("crs = %v, want EPSG:102100", document["crs"])
	}

	warnings := warnRecords(t, stderr)
	if len(warnings) != 1 {
		t.Fatalf("want one warning, got %v", warnings)
	}

	if warnings[0]["crs"] != "EPSG:102100" {
		t.Errorf("the warning does not name the code: %v", warnings[0])
	}

	supported, _ := warnings[0]["supported"].(string)
	for _, code := range geo.SupportedEPSGCodes() {
		if !strings.Contains(supported, fmt.Sprintf("EPSG:%d", code)) {
			t.Errorf("the warning does not list EPSG:%d: %v", code, warnings[0])
		}
	}
}

func TestInitAcceptsALegalCRSWithoutAWarning(t *testing.T) {
	t.Parallel()

	for _, testCase := range []struct {
		name, crs, want string
	}{
		{name: "supported code", crs: "EPSG:25832", want: "EPSG:25832"},
		{name: "stored as given", crs: "epsg:25832", want: "epsg:25832"},
		{name: "wkt", crs: `WKT:LOCAL_CS["site"]`, want: `WKT:LOCAL_CS["site"]`},
		{name: "empty", crs: "", want: "EPSG:4326"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			stdout, stderr, code := runAconiqChild(t, "--project", t.TempDir(), "--json", "init", "--crs", testCase.crs)
			if code != 0 {
				t.Fatalf("exit %d\nstderr:\n%s", code, stderr)
			}

			document := assertOneJSONDocument(t, stdout)
			if document["crs"] != testCase.want {
				t.Errorf("crs = %v, want %q", document["crs"], testCase.want)
			}

			if warnings := warnRecords(t, stderr); len(warnings) != 0 {
				t.Errorf("unexpected warnings: %v", warnings)
			}
		})
	}
}

func warnRecords(t *testing.T, stderr string) []map[string]any {
	t.Helper()

	var warnings []map[string]any

	for _, record := range jsonLogRecords(t, stderr) {
		if record["level"] == "WARN" {
			warnings = append(warnings, record)
		}
	}

	return warnings
}
