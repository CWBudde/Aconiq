package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// An Overpass server that fails is not the user's mistake, so the import exits
// 1, as an LGLN download that fails does.
func TestImportFromAFailingOverpassServerIsNoUserError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusGatewayTimeout)
	}))
	t.Cleanup(server.Close)

	_, stderr, exit := runAconiqChild(t, "--project", emptyProject(t), "--json",
		"import", "--from-osm", "52.37,9.70,52.38,9.72", "--overpass-endpoint", server.URL)

	message := failureText(t, stderr)
	if exit != 1 || !strings.Contains(message, "OSM/Overpass query failed with status 504") {
		t.Errorf("exit %d, message %q", exit, message)
	}
}
