package ocpi230

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"

	"github.com/evcorehq/ocpi230http"
	"github.com/evcorehq/ocpi230http/request"
	types "github.com/evcorehq/ocpi230types"
)

const (
	sessionIdName      = "session_id"
	preferencesSegment = "charging_preferences"
	preferencesSection = "Sessions, Sender Interface, PUT Method"
)

// PutChargingPreferencesFields holds the fields of a [PutChargingPreferences].
// Each one is required.
type PutChargingPreferencesFields struct {
	// SessionId is session_id: "Session.id of the Session for which the
	// Charging Preferences are to be set."
	SessionId types.CiString36
	// ChargingPreferences is the "Updated Charging Preferences of the driver
	// for this Session."
	ChargingPreferences types.ChargingPreferences
}

// PutChargingPreferences is the request of an eMSP to "Set/update the driver's
// Charging Preferences for this charging session", on the Sender Interface. The
// response holds a [types.ChargingPreferencesResponse].
//
// Spec: OCPI 2.3.0 Edition 2, Sessions, Sender Interface, PUT Method.
type PutChargingPreferences struct {
	sessionId types.CiString36
	object    ocpi230http.Decoded[types.ChargingPreferences]
	body      json.RawMessage
}

// NewPutChargingPreferences creates a [PutChargingPreferences]. It returns a
// [*types.ValidationError] that wraps [types.ErrEmptyValue] if SessionId is
// empty, and the errors of ocpi230http.Encode for the ChargingPreferences.
func NewPutChargingPreferences(
	fields PutChargingPreferencesFields,
) (PutChargingPreferences, error) {
	body, bodyErr := ocpi230http.Encode(fields.ChargingPreferences)

	err := errors.Join(
		request.Require(
			preferencesSection, sessionParameter(fields.SessionId.Value()),
		),
		bodyErr,
	)
	if err != nil {
		return PutChargingPreferences{}, err
	}

	return PutChargingPreferences{
		sessionId: fields.SessionId, body: body,
		object: ocpi230http.Decoded[types.ChargingPreferences]{
			Value: fields.ChargingPreferences, Unknown: nil,
		},
	}, nil
}

// Method returns "PUT".
func (PutChargingPreferences) Method() string { return http.MethodPut }

// SessionId returns the parameter session_id.
func (p PutChargingPreferences) SessionId() types.CiString36 {
	return p.sessionId
}

// Preferences returns the ChargingPreferences in the body.
func (p PutChargingPreferences) Preferences() types.ChargingPreferences {
	return p.object.Value
}

// Unknown returns the fields of a received body that the spec does not name.
func (p PutChargingPreferences) Unknown() []ocpi230http.UnknownField {
	return request.CloneUnknown(p.object.Unknown)
}

// URL returns the URL of the request. See [Request].
func (p PutChargingPreferences) URL(endpoint types.URL) (string, error) {
	return request.URL(endpoint, []request.Parameter{
		sessionParameter(p.sessionId.Value()),
		{Name: preferencesSegment, Type: "", Value: preferencesSegment},
	}, nil)
}

// Body returns the JSON of the ChargingPreferences. For a request that was
// received, it is the JSON as received.
func (p PutChargingPreferences) Body() json.RawMessage {
	return slices.Clone(p.body)
}

func (PutChargingPreferences) sealed() {}

// sessionParameter returns the parameter session_id.
func sessionParameter(value string) request.Parameter {
	return request.Parameter{
		Name: sessionIdName, Type: ciString36Type, Value: value,
	}
}

// readPutChargingPreferences reads a PUT request to the Sender Interface. The
// sessionId is the segment of the path, still escaped.
func readPutChargingPreferences(
	sessionId string, body json.RawMessage,
) (PutChargingPreferences, error) {
	named, pathErr := request.Read(
		preferencesSection, sessionParameter(sessionId), types.NewCiString36,
	)
	object, bodyErr := ocpi230http.Decode[types.ChargingPreferences](body)

	err := errors.Join(pathErr, bodyErr)
	if err != nil {
		return PutChargingPreferences{}, err
	}

	return PutChargingPreferences{
		sessionId: named, object: object, body: slices.Clone(body),
	}, nil
}
