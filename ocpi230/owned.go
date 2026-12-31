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
	getSection = "Sessions, Receiver Interface, GET Method"
	putSection = "Sessions, Receiver Interface, PUT Method"

	idName         = "id"
	ciString36Type = "CiString(36)"
)

// target is the Session that a request to the Receiver Interface names.
type target struct {
	owner     request.Owner
	sessionId types.CiString36
}

// readTarget returns the target in segments, which are targetSegments.
func readTarget(section string, segments []string) (target, error) {
	owner, ownerErr := request.ReadOwner(section, segments)
	sessionId, sessionErr := request.Read(
		section, sessionParameter(segments[request.OwnerSegments]),
		types.NewCiString36,
	)

	return target{owner: owner, sessionId: sessionId},
		errors.Join(ownerErr, sessionErr)
}

// CountryCode returns the parameter country_code.
func (t target) CountryCode() types.CiString2 { return t.owner.CountryCode }

// PartyId returns the parameter party_id.
func (t target) PartyId() types.CiString3 { return t.owner.PartyId }

// SessionId returns the parameter session_id.
func (t target) SessionId() types.CiString36 { return t.sessionId }

// URL returns the URL of the request. See [Request].
func (t target) URL(endpoint types.URL) (string, error) {
	return request.URL(endpoint, t.parameters(), nil)
}

// parameters returns every segment of the URL.
func (t target) parameters() []request.Parameter {
	return append(t.owner.Parameters(), sessionParameter(t.sessionId.Value()))
}

func (target) sealed() {}

// GetSessionFields holds the fields of a [GetSession]. Each one is required.
type GetSessionFields struct {
	// CountryCode is country_code: "Country code of the CPO performing the GET
	// on the eMSP's system."
	CountryCode types.CiString2
	// PartyId is party_id: "Party ID (Provider ID) of the CPO performing the
	// GET on the eMSP's system."
	PartyId types.CiString3
	// SessionId is session_id: "id of the Session object to get from the eMSP's
	// system."
	SessionId types.CiString36
}

// GetSession is the request of a CPO for "the current version of a Session
// object from the eMSP's system", on the Receiver Interface.
//
// Spec: OCPI 2.3.0 Edition 2, Sessions, Receiver Interface, GET Method.
type GetSession struct{ target }

// NewGetSession creates a [GetSession]. It returns an error that joins one
// [*types.ValidationError] for each parameter that is empty, which wraps
// [types.ErrEmptyValue].
func NewGetSession(fields GetSessionFields) (GetSession, error) {
	named := target{
		owner: request.Owner{
			CountryCode: fields.CountryCode, PartyId: fields.PartyId,
		},
		sessionId: fields.SessionId,
	}

	err := request.Require(getSection, named.parameters()...)
	if err != nil {
		return GetSession{}, err
	}

	return GetSession{target: named}, nil
}

// Method returns "GET".
func (GetSession) Method() string { return http.MethodGet }

// Body returns nil: a GET request has no body.
func (GetSession) Body() json.RawMessage { return nil }

// PutSession is the request of a CPO to store a new Session or to replace one,
// on the Receiver Interface.
//
// The Session replaces the whole existing object, also its charging_periods: if
// the new Session has none, the existing ones "SHALL be removed".
//
// Spec: OCPI 2.3.0 Edition 2, Sessions, Receiver Interface, PUT Method.
type PutSession struct {
	target

	object ocpi230http.Decoded[types.Session]
	body   json.RawMessage
}

// NewPutSession creates a [PutSession]. The parameters of the URL come from the
// Session, because each one names the same value.
//
// It returns an error that joins one [*types.ValidationError] for each
// parameter that is empty, which wraps [types.ErrEmptyValue].
func NewPutSession(session types.Session) (PutSession, error) {
	named := targetOf(session)

	err := request.Require(putSection, named.parameters()...)
	if err != nil {
		return PutSession{}, err
	}

	body, err := ocpi230http.Encode(session)
	if err != nil {
		return PutSession{}, err
	}

	return PutSession{
		target: named, body: body,
		object: ocpi230http.Decoded[types.Session]{
			Value: session, Unknown: nil,
		},
	}, nil
}

// Method returns "PUT".
func (PutSession) Method() string { return http.MethodPut }

// Session returns the Session in the body.
func (p PutSession) Session() types.Session { return p.object.Value }

// Unknown returns the fields of a received body that the spec does not name.
func (p PutSession) Unknown() []ocpi230http.UnknownField {
	return request.CloneUnknown(p.object.Unknown)
}

// Body returns the JSON of the Session. For a request that was received, it is
// the JSON as received.
func (p PutSession) Body() json.RawMessage { return slices.Clone(p.body) }

// targetOf returns the target that names the Session.
func targetOf(session types.Session) target {
	return target{
		owner: request.Owner{
			CountryCode: session.CountryCode(), PartyId: session.PartyId(),
		},
		sessionId: session.Id(),
	}
}

// match returns an error for each parameter that is not the same in the
// Session.
func (t target) match(session types.Session) error {
	inBody := targetOf(session)

	return errors.Join(
		t.owner.Match(putSection, inBody.owner),
		request.Match(
			idName, ciString36Type, putSection, t.sessionId, inBody.sessionId,
		),
	)
}

// readPutSession creates a PutSession from a request that was received.
func readPutSession(
	segments []string, body json.RawMessage,
) (PutSession, error) {
	named, pathErr := readTarget(putSection, segments)
	object, bodyErr := ocpi230http.Decode[types.Session](body)

	// Without an object there is nothing to compare.
	var matchErr error
	if bodyErr == nil {
		matchErr = named.match(object.Value)
	}

	err := errors.Join(pathErr, bodyErr, matchErr)
	if err != nil {
		return PutSession{}, err
	}

	return PutSession{
		target: named, object: object, body: slices.Clone(body),
	}, nil
}
