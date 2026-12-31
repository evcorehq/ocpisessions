package ocpi230

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/evcorehq/ocpi230http"
	"github.com/evcorehq/ocpi230http/request"
)

const (
	// noSegments is the number of segments of the path of a list.
	noSegments = 0
	// preferencesSegments is the number of segments of the path of the charging
	// preferences: the Session and charging_preferences.
	preferencesSegments = 2
	sessionSegment      = 0
	suffixSegment       = 1
	// targetSegments is the number of segments that name a Session on the
	// Receiver Interface: the owner and the Session.
	targetSegments = request.OwnerSegments + 1
	// noValues is the number of values of a parameter that is missing.
	noValues = 0
)

// ParseSender reads a request to the Sender Interface: a [GetList] or a
// [PutChargingPreferences].
//
// The path is the escaped part of the URL after the endpoint URL, as in
// url.URL.EscapedPath, with or without a "/" in front. The query is that of the
// URL. A GET request has no body, so its body is ignored.
//
// It returns an error that wraps:
//   - [ocpi230http.ErrUnknownRequest] if the path is not empty and is not
//     that of the charging preferences of a Session.
//   - [ocpi230http.ErrMethodNotAllowed] if the method is not GET for the
//     list, or not PUT for the charging preferences.
//   - [ocpi230http.ErrInvalidJSON] if the body is not valid JSON.
//
// For any other fault it returns an error that joins one
// *types.ValidationError for each parameter and field that is wrong.
//
// Spec: OCPI 2.3.0 Edition 2, Sessions, Sender Interface.
//
//nolint:ireturn // The path and the method decide the type.
func ParseSender(
	method, path string, query url.Values, body json.RawMessage,
) (Request, error) {
	segments := request.Segments(path)

	switch {
	case len(segments) == noSegments:
		return readGetList(method, query)
	case !isPreferences(segments):
		return nil, ocpi230http.ErrUnknownRequest
	case method != http.MethodPut:
		return nil, ocpi230http.ErrMethodNotAllowed
	default:
		found, err := readPutChargingPreferences(segments[sessionSegment], body)

		return resultOf(found, err)
	}
}

// ParseReceiver reads a request to the Receiver Interface: a [GetSession], a
// [PutSession] or a [PatchSession].
//
// The path is the escaped part of the URL after the endpoint URL, as in
// url.URL.EscapedPath, with or without a "/" in front. A GET request has no
// body, so its body is ignored.
//
// It returns an error that wraps:
//   - [ocpi230http.ErrUnknownRequest] if the path does not have three
//     segments.
//   - [ocpi230http.ErrMethodNotAllowed] if the method is not GET, PUT or
//     PATCH.
//   - [ocpi230http.ErrInvalidJSON] if the body is not valid JSON.
//
// For any other fault it returns an error that joins one
// *types.ValidationError for each parameter and field that is wrong. A
// country_code, a party_id or an id in the body that is not the same as in the
// URL is wrong. The case makes no difference. The other fields of a PATCH are
// not checked here: Apply does that.
//
// Spec: OCPI 2.3.0 Edition 2, Sessions, Receiver Interface.
//
//nolint:ireturn // The method decides the type.
func ParseReceiver(
	method, path string, body json.RawMessage,
) (Request, error) {
	segments := request.Segments(path)
	if len(segments) != targetSegments {
		return nil, ocpi230http.ErrUnknownRequest
	}

	switch method {
	case http.MethodGet:
		named, err := readTarget(getSection, segments)

		return resultOf(GetSession{target: named}, err)
	case http.MethodPut:
		found, err := readPutSession(segments, body)

		return resultOf(found, err)
	case http.MethodPatch:
		found, err := readPatchSession(segments, body)

		return resultOf(found, err)
	default:
		return nil, ocpi230http.ErrMethodNotAllowed
	}
}

// isPreferences tells if segments, which are still escaped, are the path of the
// charging preferences.
func isPreferences(segments []string) bool {
	if len(segments) != preferencesSegments {
		return false
	}

	suffix, err := url.PathUnescape(segments[suffixSegment])

	return err == nil && suffix == preferencesSegment
}

// readGetList reads a request for the list.
//
//nolint:ireturn // ParseSender returns the interface.
func readGetList(method string, query url.Values) (Request, error) {
	if method != http.MethodGet {
		return nil, ocpi230http.ErrMethodNotAllowed
	}

	page, err := ocpi230http.ParsePageRequest(query)
	if len(query[dateFromName]) == noValues {
		err = errors.Join(missingDateFrom(), err)
	}

	return resultOf(GetList{page: page}, err)
}

// resultOf returns found, or nil if there is an error.
//
//nolint:ireturn // ParseSender and ParseReceiver return the interface.
func resultOf(found Request, err error) (Request, error) {
	if err != nil {
		return nil, err
	}

	return found, nil
}
