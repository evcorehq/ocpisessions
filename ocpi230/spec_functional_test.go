//go:build !unit && !integration

package ocpi230_test

import (
	"errors"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	types "github.com/evcorehq/ocpi230types"
	"github.com/evcorehq/ocpisessions/ocpi230"
)

const (
	allExamples = -1
	urlGroup    = 1
	moduleName  = "/sessions"
	dateFrom    = "date_from"

	listKind        = "list"
	refusedKind     = "refused"
	preferencesKind = "preferences"

	pairOfURLs = 2
	oneURL     = 1
)

// TestSpecURLs reads every example URL of the Sender Interface in the Sessions
// chapter and builds the same URL again. The two URLs of a list without
// date_from are an error, because the table of the parameters requires it.
func TestSpecURLs(t *testing.T) {
	t.Parallel()

	chapter, err := os.ReadFile("testdata/spec/mod_sessions.asciidoc")
	if err != nil {
		t.Fatal(err)
	}

	sender, _, found := strings.Cut(
		string(chapter), "\n==== Receiver Interface\n",
	)
	if !found {
		t.Fatal("the chapter has no Receiver Interface")
	}

	examples := regexp.MustCompile("`\\+(https://.*)\\+`").
		FindAllStringSubmatch(sender, allExamples)

	counts := map[string]int{}

	for _, example := range examples {
		counts[checkURL(t, example[urlGroup])]++
	}

	want := map[string]int{
		listKind: pairOfURLs, refusedKind: pairOfURLs, preferencesKind: oneURL,
	}
	for name, count := range want {
		if counts[name] != count {
			t.Errorf("got %v, want %v", counts, want)
		}
	}
}

// TestSpecPatches reads the example of each PATCH, with its body, and builds
// the same URL and body again.
func TestSpecPatches(t *testing.T) {
	t.Parallel()

	const (
		patchExamples = 2
		fileGroup     = 2
	)

	spec := os.DirFS("testdata/spec")

	chapter, err := fs.ReadFile(spec, "mod_sessions.asciidoc")
	if err != nil {
		t.Fatal(err)
	}

	examples := regexp.MustCompile(`PATCH (https://\S+)\s+include::(\S+)\[]`).
		FindAllStringSubmatch(string(chapter), allExamples)
	if len(examples) != patchExamples {
		t.Errorf("got %d examples, want %d", len(examples), patchExamples)
	}

	for _, example := range examples {
		body, err := fs.ReadFile(spec, example[fileGroup])
		if err != nil {
			t.Fatal(err)
		}

		checkPatch(t, example[urlGroup], body)
	}
}

// checkPatch checks that the PATCH with the body is the same after it is read.
func checkPatch(t *testing.T, address string, body []byte) {
	t.Helper()

	sent, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}

	endpoint, path, _ := strings.Cut(address, moduleName)

	got, err := ocpi230.ParseReceiver(http.MethodPatch, path, body)
	if err != nil {
		t.Fatalf("%s: %v", address, err)
	}

	checkSameURL(t, got, endpoint+moduleName, sent)

	if got.Method() != http.MethodPatch || string(got.Body()) != string(body) {
		t.Errorf("got %s, %s", got.Method(), got.Body())
	}
}

// checkURL reads the example URL in text, builds it again, and returns its
// kind.
func checkURL(t *testing.T, text string) string {
	t.Helper()

	want, err := url.Parse(text)
	if err != nil {
		t.Fatal(err)
	}

	endpoint, _, _ := strings.Cut(text, moduleName)
	_, path, _ := strings.Cut(want.EscapedPath(), moduleName)

	kind, method, body := listKind, http.MethodGet, ""
	if strings.HasSuffix(path, "/charging_preferences") {
		kind, method = preferencesKind, http.MethodPut
		body = `{"profile_type":"CHEAP"}`
	}

	got, err := ocpi230.ParseSender(method, path, want.Query(), []byte(body))
	if !want.Query().Has(dateFrom) && kind == listKind {
		checkMissingDateFrom(t, got, err)

		return refusedKind
	}

	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}

	checkSameURL(t, got, endpoint+moduleName, want)

	return kind
}

// checkMissingDateFrom checks that there is no request, and that the missing
// date_from is the only fault in err.
func checkMissingDateFrom(t *testing.T, got ocpi230.Request, err error) {
	t.Helper()

	onlyDateFrom := slices.EqualFunc(
		types.ValidationErrors(err), []string{dateFrom},
		func(fault *types.ValidationError, field string) bool {
			return fault.Field == field &&
				errors.Is(fault, types.ErrEmptyValue)
		},
	)
	if got != nil || !onlyDateFrom {
		t.Errorf("got %v, %v, want an error for date_from", got, err)
	}
}

// checkSameURL checks that the request has the URL want. The parameters can be
// in another order, each date gets a "Z", and a "/" at the end of the path is
// not kept.
func checkSameURL(
	t *testing.T, got ocpi230.Request, endpoint string, want *url.URL,
) {
	t.Helper()

	address, err := types.NewURL(endpoint)
	if err != nil {
		t.Fatal(err)
	}

	text, err := got.URL(address)
	if err != nil {
		t.Fatal(err)
	}

	built, err := url.Parse(text)
	if err != nil {
		t.Fatal(err)
	}

	query := want.Query()
	for _, name := range []string{dateFrom, "date_to"} {
		if query.Has(name) {
			query.Set(name, strings.TrimSuffix(query.Get(name), "Z")+"Z")
		}
	}

	expected := *want
	expected.Path = strings.TrimSuffix(want.Path, "/")
	expected.RawQuery = query.Encode()
	built.RawQuery = built.Query().Encode()

	if built.String() != expected.String() {
		t.Errorf("got %s, want %s", built, &expected)
	}
}
