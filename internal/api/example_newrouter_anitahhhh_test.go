package api_test

import (
	"fmt"

	"github.com/soroworks/soroforge/internal/api"
)

func ExampleNewRouter() {
	router, err := api.NewRouter(api.Options{
		Service:   &fakeService{},
		Tokens:    []api.Token{api.NewToken("ci", "example-token-long-enough", false)},
		Readiness: healthyReadiness{},
	})
	fmt.Println(err)
	fmt.Println(router != nil)
	// Output:
	// <nil>
	// true
}
