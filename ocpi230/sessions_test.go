//go:build !functional && !integration

package ocpi230_test

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/evcorehq/ocpi230http"
	types "github.com/evcorehq/ocpi230types"
	"github.com/evcorehq/ocpisessions/ocpi230"
)

const (
	endpoint = "https://www.server.com/ocpi/2.3.0/sessions"

	preferencesPath = "/1234/charging_preferences"
	preferencesBody = `{"profile_type":"GREEN"}`

	sessionIdName = "session_id"
	dateFromName  = "date_from"
	limitName     = "limit"
	date          = "2019-01-28T12:00:00Z"

	slash     = "/"
	idTooLong = 37
)

// must returns value, or stops the test if there is an error.
func must[T any](tb testing.TB) func(value T, err error) T {
	tb.Helper()

	return func(value T, err error) T {
		tb.Helper()

		if err != nil {
			tb.Fatal(err)
		}

		return value
	}
}

// newId returns the CiString(36) in text.
func newId(tb testing.TB, text string) types.CiString36 {
	tb.Helper()

	return must[types.CiString36](tb)(types.NewCiString36(text))
}

// newPreferences returns the ChargingPreferences in preferencesBody.
func newPreferences(tb testing.TB) types.ChargingPreferences {
	tb.Helper()

	return must[ocpi230http.Decoded[types.ChargingPreferences]](tb)(
		ocpi230http.Decode[types.ChargingPreferences](
			json.RawMessage(preferencesBody),
		),
	).Value
}

// checkFaults checks that err holds one error for each of fields, in order,
// that wraps sentinel.
func checkFaults(t *testing.T, err, sentinel error, fields ...string) {
	t.Helper()

	if !slices.EqualFunc(
		types.ValidationErrors(err), fields,
		func(fault *types.ValidationError, field string) bool {
			return fault.Field == field && errors.Is(fault, sentinel)
		},
	) {
		t.Errorf("got %v, want %v for %q", err, sentinel, fields)
	}
}

// checkDotSegments checks that each fault in err is an identifier "." or "..",
// the only ones that a URL cannot hold.
func checkDotSegments(t *testing.T, err error) {
	t.Helper()

	if slices.ContainsFunc(
		types.ValidationErrors(err), func(fault *types.ValidationError) bool {
			return fault.Value != "." && fault.Value != ".."
		},
	) {
		t.Errorf("got %v, want only faults of dot segments", err)
	}
}

// checkRequest checks the method, the URL and the body of a request.
func checkRequest(
	t *testing.T, got ocpi230.Request, method, path, body string,
) {
	t.Helper()

	text, err := got.URL(must[types.URL](t)(types.NewURL(endpoint)))
	if err != nil || text != endpoint+path {
		t.Errorf("got the URL %s, %v, want %s", text, err, endpoint+path)
	}

	if got.Method() != method || string(got.Body()) != body {
		t.Errorf("got %s, %s", got.Method(), got.Body())
	}
}

func TestGetList_KeepsThePage(t *testing.T) {
	t.Parallel()

	query := url.Values{dateFromName: {date}, limitName: {"100"}}
	page := must[ocpi230http.PageRequest](t)(
		ocpi230http.ParsePageRequest(query),
	)
	sent := must[ocpi230.GetList](t)(ocpi230.NewGetList(page))
	checkRequest(
		t, sent, http.MethodGet,
		"?date_from=2019-01-28T12%3A00%3A00Z&limit=100", "",
	)

	if !reflect.DeepEqual(sent.Page(), page) {
		t.Errorf("got the page %v, want %v", sent.Page(), page)
	}

	for _, path := range []string{"", slash} {
		got, err := ocpi230.ParseSender(http.MethodGet, path, query, nil)
		if err != nil || !reflect.DeepEqual(got, sent) {
			t.Errorf("%q: got %v, %v, want %v", path, got, err, sent)
		}
	}
}

// The request says that it starts at offset 0, so its URL must say so too.
func TestGetList_RefusesAnEndpointWithAPage(t *testing.T) {
	t.Parallel()

	page := must[ocpi230http.PageRequest](t)(ocpi230http.ParsePageRequest(
		url.Values{"date_from": {"2019-01-28T12:00:00Z"}},
	))
	sent := must[ocpi230.GetList](t)(ocpi230.NewGetList(page))
	address := must[types.URL](t)(types.NewURL(endpoint + "?offset=100"))

	text, err := sent.URL(address)
	if text != "" || !errors.Is(err, types.ErrInvalidValue) {
		t.Errorf("got %q, %v", text, err)
	}
}

func TestGetList_NeedsDateFrom(t *testing.T) {
	t.Parallel()

	var page ocpi230http.PageRequest

	_, err := ocpi230.NewGetList(page)
	checkFaults(t, err, types.ErrEmptyValue, dateFromName)

	_, err = ocpi230.GetList{}.URL(must[types.URL](t)(types.NewURL(endpoint)))
	checkFaults(t, err, types.ErrEmptyValue, dateFromName)

	_, err = ocpi230.GetList{}.URL(types.URL{})
	checkFaults(t, err, types.ErrEmptyValue, dateFromName, "endpoint")

	_, err = ocpi230.ParseSender(
		http.MethodGet, "", url.Values{dateFromName: {}}, nil,
	)
	checkFaults(t, err, types.ErrEmptyValue, dateFromName)

	for text, fields := range map[string][]string{
		"":                  {dateFromName},
		"date_from=":        {dateFromName},
		"limit=":            {dateFromName, limitName},
		"date_from=&limit=": {dateFromName, limitName},
	} {
		query := must[url.Values](t)(url.ParseQuery(text))

		got, err := ocpi230.ParseSender(http.MethodGet, "", query, nil)
		if got != nil {
			t.Errorf("%q: got %v, want nil", text, got)
		}

		checkFaults(t, err, types.ErrEmptyValue, fields...)
	}
}

func TestPutChargingPreferences_RoundTrips(t *testing.T) {
	t.Parallel()

	fields := ocpi230.PutChargingPreferencesFields{
		SessionId: newId(t, "1234"), ChargingPreferences: newPreferences(t),
	}
	sent := must[ocpi230.PutChargingPreferences](t)(
		ocpi230.NewPutChargingPreferences(fields),
	)
	checkRequest(t, sent, http.MethodPut, preferencesPath, preferencesBody)

	if sent.SessionId() != fields.SessionId || !reflect.DeepEqual(
		sent.Preferences(), fields.ChargingPreferences,
	) {
		t.Errorf("got %v, want %v", sent, fields)
	}

	got, err := ocpi230.ParseSender(
		http.MethodPut, preferencesPath, nil, sent.Body(),
	)
	if err != nil || !reflect.DeepEqual(got, sent) {
		t.Errorf("got %v, %v, want %v", got, err, sent)
	}
}

func TestPutChargingPreferences_KeepsTheReceivedBody(t *testing.T) {
	t.Parallel()

	body := []byte(`{ "profile_type": "FAST", "vendor": 1 }`)
	want := string(body)

	request, err := ocpi230.ParseSender(
		http.MethodPut, preferencesPath, nil, body,
	)

	got, isPut := request.(ocpi230.PutChargingPreferences)
	if err != nil || !isPut {
		t.Fatalf("got %v, %v", request, err)
	}

	clear(body)
	clear(got.Body())

	if string(got.Body()) != want {
		t.Errorf("got %s, want %s", got.Body(), want)
	}

	checkUnknownCopied(t, got.Unknown)
}

func TestPutChargingPreferences_NeedsASession(t *testing.T) {
	t.Parallel()

	_, err := ocpi230.NewPutChargingPreferences(
		ocpi230.PutChargingPreferencesFields{
			SessionId:           types.CiString36{},
			ChargingPreferences: newPreferences(t),
		},
	)
	checkFaults(t, err, types.ErrEmptyValue, sessionIdName)
}

func TestPutChargingPreferences_NeedsPreferences(t *testing.T) {
	t.Parallel()

	_, err := ocpi230.NewPutChargingPreferences(
		ocpi230.PutChargingPreferencesFields{
			SessionId:           newId(t, "1234"),
			ChargingPreferences: types.ChargingPreferences{},
		},
	)
	if err == nil {
		t.Error("got no error for preferences that were never set")
	}
}

func TestParseSender_ReportsEveryFault(t *testing.T) {
	t.Parallel()

	got, err := ocpi230.ParseSender(
		http.MethodPut, "//charging_preferences", nil, []byte(`{}`),
	)
	if got != nil {
		t.Errorf("got %v, want nil", got)
	}

	checkFaults(t, err, types.ErrEmptyValue, sessionIdName, "profile_type")

	_, err = ocpi230.ParseSender(
		http.MethodPut,
		slash+strings.Repeat("a", idTooLong)+"/charging_preferences",
		nil, []byte(preferencesBody),
	)
	checkFaults(t, err, types.ErrInvalidValue, sessionIdName)
}

func TestParseSender_ReadsAnEscapedSuffix(t *testing.T) {
	t.Parallel()

	got, err := ocpi230.ParseSender(
		http.MethodPut, "/1234/charging%5Fpreferences",
		nil, []byte(preferencesBody),
	)
	if err != nil {
		t.Fatal(err)
	}

	checkRequest(t, got, http.MethodPut, preferencesPath, preferencesBody)
}

func TestParseSender_RefusesOtherRequests(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		method, path string
		want         error
	}{
		{http.MethodPost, "", ocpi230http.ErrMethodNotAllowed},
		{http.MethodPut, "", ocpi230http.ErrMethodNotAllowed},
		{
			http.MethodGet, preferencesPath,
			ocpi230http.ErrMethodNotAllowed,
		},
		{http.MethodGet, "/1234", ocpi230http.ErrUnknownRequest},
		{http.MethodPut, "/1234", ocpi230http.ErrUnknownRequest},
		{http.MethodPut, "/1234/other", ocpi230http.ErrUnknownRequest},
		{http.MethodPut, "/1234/%zz", ocpi230http.ErrUnknownRequest},
		{
			http.MethodPut, preferencesPath + slash,
			ocpi230http.ErrUnknownRequest,
		},
		{http.MethodPut, preferencesPath, ocpi230http.ErrInvalidJSON},
	} {
		got, err := ocpi230.ParseSender(test.method, test.path, nil, nil)
		checkRefused(t, got, err, test.want)
	}
}

func FuzzParseSender(f *testing.F) {
	f.Add(http.MethodGet, "", "date_from="+date, "")
	f.Add(http.MethodGet, slash, "limit=1&limit=2", "")
	f.Add(http.MethodPut, preferencesPath, "", preferencesBody)
	f.Add(http.MethodPut, "/%2F/charging_preferences", "", `{"a":null}`)

	address := must[types.URL](f)(types.NewURL(endpoint))

	f.Fuzz(func(t *testing.T, method, path, rawQuery, body string) {
		query, err := url.ParseQuery(rawQuery)
		if err != nil {
			return
		}

		got, err := ocpi230.ParseSender(method, path, query, []byte(body))
		if err == nil {
			checkRoundTrip(t, got, address)
		} else {
			checkRefused(t, got, err, parseErrors()...)
		}
	})
}

// parseErrors returns the errors that ParseSender and ParseReceiver list.
func parseErrors() []error {
	return []error{
		ocpi230http.ErrUnknownRequest, ocpi230http.ErrMethodNotAllowed,
		types.ErrEmptyValue, types.ErrInvalidValue, ocpi230http.ErrInvalidJSON,
	}
}

// checkRefused checks that there is no request, and that err is one of kinds.
func checkRefused(
	t *testing.T, got ocpi230.Request, err error, kinds ...error,
) {
	t.Helper()

	if got != nil || !slices.ContainsFunc(
		kinds, func(kind error) bool { return errors.Is(err, kind) },
	) {
		t.Errorf("got %v with the error %v, want %v", got, err, kinds)
	}
}

// checkRoundTrip builds the URL of a request that was read, and reads it again.
func checkRoundTrip(t *testing.T, want ocpi230.Request, address types.URL) {
	t.Helper()

	text, err := want.URL(address)
	if err != nil {
		// "." and ".." can be read, but not sent.
		checkFaults(t, err, types.ErrInvalidValue, sessionIdName)
		checkDotSegments(t, err)

		return
	}

	parsed := must[*url.URL](t)(url.Parse(text))
	path := strings.TrimPrefix(parsed.EscapedPath(), "/ocpi/2.3.0/sessions")

	got, err := ocpi230.ParseSender(
		want.Method(), path, parsed.Query(), want.Body(),
	)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
}
