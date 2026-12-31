//go:build !functional && !integration

package ocpi230_test

import (
	"fmt"
	"net/http"

	"github.com/evcorehq/ocpi230http"
	types "github.com/evcorehq/ocpi230types"
	"github.com/evcorehq/ocpisessions/ocpi230"
)

// noOffset asks for the first page.
const noOffset = 0

// An eMSP asks a CPO for the Sessions that changed since a date.
func ExampleNewGetList() {
	dateFrom, _ := types.NewDateTime("2019-01-28T12:00:00Z")
	endpoint, _ := types.NewURL("https://www.server.com/ocpi/2.3.0/sessions")

	page, _ := ocpi230http.NewPageRequest(ocpi230http.PageRequestFields{
		DateFrom: &dateFrom, DateTo: nil, Offset: noOffset, Limit: nil,
	})

	request, err := ocpi230.NewGetList(page)
	if err != nil {
		fmt.Println(err)

		return
	}

	address, err := request.URL(endpoint)
	fmt.Println(request.Method(), address, err)
	// Output:
	// GET https://www.server.com/ocpi/2.3.0/sessions?date_from=2019-01-28T12%3A00%3A00Z <nil>
}

// An eMSP sends the preferences of the driver for a Session.
func ExampleNewPutChargingPreferences() {
	sessionId, _ := types.NewCiString36("1234")
	endpoint, _ := types.NewURL("https://www.server.com/ocpi/2.3.0/sessions")

	preferences, _ := types.NewChargingPreferences(
		types.ChargingPreferencesFields{
			ProfileType: types.ProfileTypeGreen, DepartureTime: nil,
			EnergyNeed: nil, DischargeAllowed: nil,
		},
	)

	request, err := ocpi230.NewPutChargingPreferences(
		ocpi230.PutChargingPreferencesFields{
			SessionId: sessionId, ChargingPreferences: preferences,
		},
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	address, err := request.URL(endpoint)
	fmt.Println(request.Method(), address, err)
	fmt.Println(string(request.Body()))
	// Output:
	// PUT https://www.server.com/ocpi/2.3.0/sessions/1234/charging_preferences <nil>
	// {"profile_type":"GREEN"}
}

// A CPO reads a request. The path is the part of the URL after its own endpoint
// URL.
func ExampleParseSender() {
	request, err := ocpi230.ParseSender(
		http.MethodPut, "/1234/charging_preferences", nil,
		[]byte(`{"profile_type":"FAST"}`),
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	switch request := request.(type) {
	case ocpi230.GetList:
		fmt.Println("the list", request.Page())
	case ocpi230.PutChargingPreferences:
		fmt.Println(
			request.SessionId(), request.Preferences().ProfileType(),
		)
	default:
		fmt.Println(request.Method())
	}
	// Output:
	// 1234 FAST
}

// An eMSP reads a Session that a CPO sends. The Session in the body must be the
// one that the URL names.
func ExampleParseReceiver() {
	body := []byte(`{
		"country_code": "NL", "party_id": "STK", "id": "101",
		"start_date_time": "2020-03-09T10:17:09Z", "kwh": 0.0,
		"cdr_token": {
			"country_code": "NL", "party_id": "TST", "uid": "123abc",
			"type": "RFID", "contract_id": "NL-TST-C12345678-S"
		},
		"auth_method": "WHITELIST", "location_id": "LOC1", "evse_uid": "3256",
		"connector_id": "1", "currency": "EUR", "status": "PENDING",
		"last_updated": "2020-03-09T10:17:09Z"
	}`)

	request, err := ocpi230.ParseReceiver(http.MethodPut, "/NL/STK/101", body)
	if err != nil {
		fmt.Println(err)

		return
	}

	if put, isPut := request.(ocpi230.PutSession); isPut {
		fmt.Println(put.SessionId(), put.Session().Status())
	}
	// Output:
	// 101 PENDING
}

// An eMSP puts the changes of a CPO on the Session that it has stored. The
// Charging Period is added to the existing ones.
func ExamplePatchSession() {
	stored, err := ocpi230http.Decode[types.Session]([]byte(`{
		"country_code": "NL", "party_id": "STK", "id": "101",
		"start_date_time": "2020-03-09T10:17:09Z", "kwh": 5.0,
		"cdr_token": {
			"country_code": "NL", "party_id": "TST", "uid": "123abc",
			"type": "RFID", "contract_id": "NL-TST-C12345678-S"
		},
		"auth_method": "WHITELIST", "location_id": "LOC1", "evse_uid": "3256",
		"connector_id": "1", "currency": "EUR", "status": "ACTIVE",
		"charging_periods": [{
			"start_date_time": "2020-03-09T10:17:09Z",
			"dimensions": [{"type": "ENERGY", "volume": 5.0}]
		}],
		"last_updated": "2020-03-09T10:17:09Z"
	}`))
	if err != nil {
		fmt.Println(err)

		return
	}

	request, err := ocpi230.ParseReceiver(
		http.MethodPatch, "/NL/STK/101", []byte(`{
			"kwh": 15.0,
			"charging_periods": [{
				"start_date_time": "2020-03-09T10:32:09Z",
				"dimensions": [{"type": "ENERGY", "volume": 10.0}]
			}],
			"last_updated": "2020-03-09T10:32:09Z"
		}`),
	)
	if err != nil {
		fmt.Println(err)

		return
	}

	if patch, isPatch := request.(ocpi230.PatchSession); isPatch {
		changed, err := patch.Patch().Apply(stored.Value)
		fmt.Println(changed.Value.Kwh(), err)

		for _, period := range changed.Value.ChargingPeriods() {
			fmt.Println(period.StartDateTime())
		}
	}
	// Output:
	// 15 <nil>
	// 2020-03-09T10:17:09Z
	// 2020-03-09T10:32:09Z
}
