//go:build !unit && !integration

package ocpi230_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	"github.com/evcorehq/ocpisessions/ocpi230"
)

// An eMSP reads the requests of a CPO. http.StripPrefix removes the path of the
// endpoint URL.
func ExampleReadReceiverRequest() {
	const (
		maxBody      = 1 << 20
		endpointPath = "/ocpi/2.3.0/sessions"
	)

	handler := http.StripPrefix(endpointPath, http.HandlerFunc(
		func(writer http.ResponseWriter, received *http.Request) {
			received.Body = http.MaxBytesReader(writer, received.Body, maxBody)

			request, err := ocpi230.ReadReceiverRequest(received)
			if err != nil {
				fmt.Println(err)

				return
			}

			if request, ok := request.(ocpi230.PatchSession); ok {
				fmt.Println(
					request.SessionId(), string(request.Patch().Field("kwh")),
				)
			}
		},
	))

	received := httptest.NewRequestWithContext(
		context.Background(), http.MethodPatch,
		endpointPath+"/BE/BEC/101", strings.NewReader(
			`{"kwh":15,"last_updated":"2020-03-09T10:17:09Z"}`,
		),
	)
	received.Header.Set("Content-Type", "application/json")

	handler.ServeHTTP(httptest.NewRecorder(), received)
	// Output:
	// 101 15
}
