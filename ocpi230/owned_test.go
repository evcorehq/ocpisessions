//go:build !functional && !integration

package ocpi230_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/evcorehq/ocpi230http"
	types "github.com/evcorehq/ocpi230types"
	"github.com/evcorehq/ocpisessions/ocpi230"
)

const (
	sessionPath = "/NL/STK/101"
	sessionJSON = `{"country_code":"NL","party_id":"STK","id":"101",` +
		`"start_date_time":"2020-03-09T10:17:09Z","kwh":0,"cdr_token":{` +
		`"country_code":"NL","party_id":"TST","uid":"123abc","type":"RFID",` +
		`"contract_id":"NL-TST-C12345678-S"},"auth_method":"WHITELIST",` +
		`"location_id":"LOC1","evse_uid":"3256","connector_id":"1",` +
		`"currency":"EUR","status":"PENDING",` +
		`"last_updated":"2020-03-09T10:17:09Z"}`

	countryCodeName = "country_code"
	partyIdName     = "party_id"
	idName          = "id"

	once       = 1
	wantFormat = "got %v, %v, want %v"
)

// newSession returns the Session in sessionJSON.
func newSession(tb testing.TB) types.Session {
	tb.Helper()

	return must[ocpi230http.Decoded[types.Session]](tb)(
		ocpi230http.Decode[types.Session](json.RawMessage(sessionJSON)),
	).Value
}

func TestGetSession_RoundTrips(t *testing.T) {
	t.Parallel()

	sent := must[ocpi230.GetSession](t)(ocpi230.NewGetSession(
		ocpi230.GetSessionFields{
			CountryCode: newSession(t).CountryCode(),
			PartyId:     newSession(t).PartyId(), SessionId: newId(t, "101"),
		},
	))
	checkRequest(t, sent, http.MethodGet, sessionPath, "")

	if sent.CountryCode().Value() != "NL" || sent.PartyId().Value() != "STK" ||
		sent.SessionId().Value() != "101" {
		t.Errorf("got %v", sent)
	}

	got, err := ocpi230.ParseReceiver(http.MethodGet, sessionPath, nil)
	if err != nil || !reflect.DeepEqual(got, sent) {
		t.Errorf(wantFormat, got, err, sent)
	}
}

func TestReceiver_NeedsEachParameter(t *testing.T) {
	t.Parallel()

	var fields ocpi230.GetSessionFields

	names := []string{countryCodeName, partyIdName, sessionIdName}

	_, err := ocpi230.NewGetSession(fields)
	checkFaults(t, err, types.ErrEmptyValue, names...)

	_, err = ocpi230.NewPutSession(types.Session{})
	checkFaults(t, err, types.ErrEmptyValue, names...)

	_, err = ocpi230.ParseReceiver(http.MethodGet, "///", nil)
	checkFaults(t, err, types.ErrEmptyValue, names...)
}

func TestPutSession_RoundTrips(t *testing.T) {
	t.Parallel()

	sent := must[ocpi230.PutSession](t)(
		ocpi230.NewPutSession(newSession(t)),
	)
	checkRequest(t, sent, http.MethodPut, sessionPath, sessionJSON)

	got, err := ocpi230.ParseReceiver(
		http.MethodPut, sessionPath, []byte(sessionJSON),
	)
	if err != nil || !reflect.DeepEqual(got, sent) {
		t.Errorf(wantFormat, got, err, sent)
	}
}

func TestPutSession_KeepsTheReceivedBody(t *testing.T) {
	t.Parallel()

	body := strings.Replace(sessionJSON, `{`, `{ "vendor": 1, `, once)

	// The case of an identifier makes no difference.
	received := must[ocpi230.Request](t)(ocpi230.ParseReceiver(
		http.MethodPut, "/nl/stk/101", []byte(body),
	))
	checkRequest(t, received, http.MethodPut, "/nl/stk/101", body)

	got, isPut := received.(ocpi230.PutSession)
	if !isPut || !reflect.DeepEqual(got.Session(), newSession(t)) {
		t.Errorf("got %v", received)
	}

	checkUnknownCopied(t, got.Unknown)
}

func TestPutSession_RefusesAnotherObject(t *testing.T) {
	t.Parallel()

	for path, names := range map[string][]string{
		"/BE/BEC/1":    {countryCodeName, partyIdName, idName},
		"/NL/STK/1":    {idName},
		"/NLD/STK/101": {countryCodeName},
	} {
		_, err := ocpi230.ParseReceiver(
			http.MethodPut, path, []byte(sessionJSON),
		)
		checkFaults(t, err, types.ErrInvalidValue, names...)
	}
}

func TestParseReceiver_RefusesOtherRequests(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		method, path string
		want         error
	}{
		{http.MethodGet, "/NL/STK", ocpi230http.ErrUnknownRequest},
		{
			http.MethodPut, sessionPath + "/charging_periods",
			ocpi230http.ErrUnknownRequest,
		},
		{http.MethodPost, sessionPath, ocpi230http.ErrMethodNotAllowed},
		{http.MethodDelete, sessionPath, ocpi230http.ErrMethodNotAllowed},
		{http.MethodPut, sessionPath, ocpi230http.ErrInvalidJSON},
	} {
		got, err := ocpi230.ParseReceiver(test.method, test.path, nil)
		checkRefused(t, got, err, test.want)
	}
}

func FuzzParseReceiver(f *testing.F) {
	f.Add(http.MethodGet, sessionPath, "")
	f.Add(http.MethodGet, "/NL/STK/..", "")
	f.Add(http.MethodPut, sessionPath, sessionJSON)
	f.Add(http.MethodPatch, sessionPath, patchJSON)

	address := must[types.URL](f)(types.NewURL(endpoint))

	f.Fuzz(func(t *testing.T, method, path, body string) {
		got, err := ocpi230.ParseReceiver(method, path, []byte(body))
		if err != nil {
			checkRefused(t, got, err, parseErrors()...)

			return
		}

		text, err := got.URL(address)
		if err != nil {
			// "." and ".." can be read, but not sent.
			checkRefused(t, nil, err, types.ErrInvalidValue)
			checkDotSegments(t, err)

			return
		}

		again, err := ocpi230.ParseReceiver(
			method, strings.TrimPrefix(text, endpoint), got.Body(),
		)
		if err != nil || !reflect.DeepEqual(again, got) {
			t.Errorf(wantFormat, again, err, got)
		}
	})
}

// checkUnknownCopied fails the test unless a request returns the one unknown
// field vendor, and keeps it when a caller changes the result.
func checkUnknownCopied(
	t *testing.T, unknown func() []ocpi230http.UnknownField,
) {
	t.Helper()

	const twice = 2

	want := []ocpi230http.UnknownField{
		{Path: "vendor", Value: json.RawMessage("1")},
	}

	for range twice {
		got := unknown()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}

		for _, field := range got {
			clear(field.Value)
		}
	}
}
