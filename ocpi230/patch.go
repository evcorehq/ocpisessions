package ocpi230

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/evcorehq/ocpi230http"
	"github.com/evcorehq/ocpi230http/request"
	types "github.com/evcorehq/ocpi230types"
)

const patchSection = "Sessions, Receiver Interface, PATCH Method"

// PatchSessionFields holds the fields of a [PatchSession]. Each one is
// required.
type PatchSessionFields struct {
	// CountryCode is country_code: the country code of the CPO.
	CountryCode types.CiString2
	// PartyId is party_id: the party ID of the CPO.
	PartyId types.CiString3
	// SessionId is session_id: the id of the Session to change.
	SessionId types.CiString36
	// Patch holds the fields of the Session that change.
	Patch ocpi230http.Patch[types.Session]
}

// PatchSession is the request of a CPO to change fields of a Session, on the
// Receiver Interface.
//
// Its charging_periods are added to those of the stored Session. To replace or
// remove a period, send the whole Session with a [PutSession].
//
// Spec: OCPI 2.3.0 Edition 2, Sessions, Receiver Interface, PATCH Method.
type PatchSession struct {
	target

	changes ocpi230http.Patch[types.Session]
}

// NewPatchSession creates a [PatchSession].
//
// It returns an error that joins one [*types.ValidationError] for each fault. A
// parameter that is empty, or a Patch that was never set, wraps
// [types.ErrEmptyValue]. A country_code, a party_id or an id in the Patch that
// is not the same as the parameter wraps [types.ErrInvalidValue].
func NewPatchSession(fields PatchSessionFields) (PatchSession, error) {
	named := target{
		owner: request.Owner{
			CountryCode: fields.CountryCode, PartyId: fields.PartyId,
		},
		sessionId: fields.SessionId,
	}

	err := errors.Join(
		request.Require(patchSection, append(
			named.parameters(), request.Parameter{
				Name: "last_updated", Type: "DateTime",
				Value: string(fields.Patch.Field("last_updated")),
			},
		)...),
		named.matchFields(fields.Patch),
	)
	if err != nil {
		return PatchSession{}, err
	}

	return PatchSession{target: named, changes: fields.Patch}, nil
}

// Method returns "PATCH".
func (PatchSession) Method() string { return http.MethodPatch }

// Body returns the JSON of the fields that change. For a request that was
// received, it is the JSON as received.
func (p PatchSession) Body() json.RawMessage { return p.changes.Body() }

// Patch returns the fields that change. Its Apply method puts them on the
// stored Session.
func (p PatchSession) Patch() ocpi230http.Patch[types.Session] {
	return p.changes
}

// matchFields returns an error for each identifier in the body of a PATCH that
// is not the same as in the URL.
func (t target) matchFields(body request.Fields) error {
	return errors.Join(
		t.owner.MatchFields(patchSection, body),
		request.MatchField(patchSection, request.Field{
			Name: idName, Type: ciString36Type, Value: body.Field(idName),
		}, t.sessionId, types.NewCiString36),
	)
}

// readPatchSession creates a PatchSession from a request that was received.
func readPatchSession(
	segments []string, body json.RawMessage,
) (PatchSession, error) {
	named, pathErr := readTarget(patchSection, segments)
	changes, bodyErr := ocpi230http.NewPatch[types.Session](body)

	// Only one of them has fields: changes has none if NewPatch refused body.
	err := errors.Join(
		pathErr, bodyErr, named.matchFields(changes),
		named.matchFields(request.RefusedFields(body, bodyErr)),
	)
	if err != nil {
		return PatchSession{}, err
	}

	return PatchSession{target: named, changes: changes}, nil
}
