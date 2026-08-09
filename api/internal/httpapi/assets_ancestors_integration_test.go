package httpapi_test

import (
	"encoding/json"
	"net/http"
	"testing"
)

// ancestorsOf reads GET /api/assets/{id}/ancestors and returns the ids in
// the order the API returned them.
func ancestorsOf(t *testing.T, serverURL, assetID string) ([]string, int) {
	t.Helper()

	resp, err := http.Get(serverURL + "/api/assets/" + assetID + "/ancestors")
	if err != nil {
		t.Fatalf("GET ancestors: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode
	}

	var body struct {
		Items []struct {
			AssetID string `json:"assetId"`
		} `json:"items"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatalf("decode ancestors: %v", err)
	}

	ids := make([]string, len(body.Items))
	for i, item := range body.Items {
		ids[i] = item.AssetID
	}
	return ids, resp.StatusCode
}

// threeLevelCSV builds a Substation → Switchboard → Panel chain plus a
// second Substation, so a test can tell "the chain of THIS Asset" from
// "every Asset above something".
const threeLevelCSV = "SS-1,,SUBSTATION,Root One,IN_SERVICE,22,,,,,15/2/09\n" +
	"SS-2,,SUBSTATION,Root Two,IN_SERVICE,22,,,,,15/2/09\n" +
	"SWB-1,SS-1,SWITCHBOARD,Board One,IN_SERVICE,11,,,,,15/2/09\n" +
	"PNL-1,SWB-1,SWITCHBOARD_PANEL,Panel One,IN_SERVICE,,,,,,15/2/09\n"

func TestAssetAncestors_ReturnsChainRootFirstExcludingTheAssetItself(t *testing.T) {
	server, _ := testServer(t)
	postCSV(t, server.URL, csvHeader+"\n"+threeLevelCSV)

	ids, status := ancestorsOf(t, server.URL, "PNL-1")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}

	// Root-first, and the Asset itself is absent: the client expands the
	// ancestors to reveal the selection, so including the selection would
	// expand it too and open a branch the user did not ask for.
	want := []string{"SS-1", "SWB-1"}
	if len(ids) != len(want) {
		t.Fatalf("ancestors = %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Errorf("ancestors = %v, want %v (order matters: root first)", ids, want)
			break
		}
	}
}

func TestAssetAncestors_Substation_ReturnsEmptyNotNull(t *testing.T) {
	server, _ := testServer(t)
	postCSV(t, server.URL, csvHeader+"\n"+threeLevelCSV)

	ids, status := ancestorsOf(t, server.URL, "SS-1")
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if len(ids) != 0 {
		t.Errorf("ancestors of a Substation = %v, want none", ids)
	}
}

// TestAssetAncestors_UnknownAsset_Returns404 pins the distinction a stale
// deep link depends on. A Substation and a nonexistent Asset both have zero
// ancestors, so returning an empty list for both would render a dead link
// as a root-level Asset rather than as a clear not-found state.
func TestAssetAncestors_UnknownAsset_Returns404(t *testing.T) {
	server, _ := testServer(t)
	postCSV(t, server.URL, csvHeader+"\n"+threeLevelCSV)

	_, status := ancestorsOf(t, server.URL, "NO-SUCH-ASSET")
	if status != http.StatusNotFound {
		t.Errorf("status = %d, want 404", status)
	}
}

// TestAssetAncestors_OnlyThisAssetsChain guards against a query that walks
// the whole table rather than one chain — SS-2 is a second root with no
// relationship to PNL-1 and must never appear in its ancestry.
func TestAssetAncestors_OnlyThisAssetsChain(t *testing.T) {
	server, _ := testServer(t)
	postCSV(t, server.URL, csvHeader+"\n"+threeLevelCSV)

	ids, status := ancestorsOf(t, server.URL, "PNL-1")
	// Asserted explicitly: without it this test passes vacuously on any
	// failure, since a non-200 yields an empty slice and the loop below
	// never runs. It did exactly that while the query was broken.
	if status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if len(ids) == 0 {
		t.Fatal("ancestors = [], want the chain above PNL-1")
	}
	for _, id := range ids {
		if id == "SS-2" {
			t.Fatalf("ancestors = %v, must not include the unrelated root SS-2", ids)
		}
	}
}
