package ocpi230

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"

	"github.com/evcorehq/ocpi230http"
	"github.com/evcorehq/ocpi230http/request"
	types "github.com/evcorehq/ocpi230types"
)

const (
	dateFromName = "date_from"
	listSection  = "Sessions, Sender Interface, GET Method"
)

// GetList is the request for a page of the Sessions of a CPO, on the Sender
// Interface.
//
// Spec: OCPI 2.3.0 Edition 2, Sessions, Sender Interface, GET Method.
type GetList struct {
	page ocpi230http.PageRequest
}

// NewGetList creates a [GetList]. The parameter date_from of page is required:
// "Only return Sessions that have last_updated after or equal to this
// Date/Time (inclusive)." Without it, NewGetList returns a
// [*types.ValidationError] that wraps [types.ErrEmptyValue].
func NewGetList(page ocpi230http.PageRequest) (GetList, error) {
	if page.DateFrom() == nil {
		return GetList{}, missingDateFrom()
	}

	return GetList{page: page}, nil
}

// Method returns "GET".
func (GetList) Method() string { return http.MethodGet }

// Page returns the parameters date_from, date_to, offset and limit.
func (g GetList) Page() ocpi230http.PageRequest { return g.page }

// URL returns the URL of the request. See [Request].
func (g GetList) URL(endpoint types.URL) (string, error) {
	query := url.Values{}
	g.page.Write(query)

	text, err := request.URL(endpoint, nil, query)
	if g.page.DateFrom() == nil {
		return "", errors.Join(missingDateFrom(), err)
	}

	return text, err
}

// Body returns nil: a GET request has no body.
func (GetList) Body() json.RawMessage { return nil }

func (GetList) sealed() {}

// missingDateFrom returns the error for a list without date_from.
func missingDateFrom() error {
	return request.Require(listSection, request.Parameter{
		Name: dateFromName, Type: "DateTime", Value: "",
	})
}
