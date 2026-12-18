package pkg

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return fn(request) }

func TestCompareTransportRequiresDryRun(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete} {
		for _, query := range []string{"", "?dryRun=All"} {
			t.Run(method+query, func(t *testing.T) {
				called := false
				ctx := context.WithValue(context.Background(), struct{}{}, "scan")
				transport := contextTransport{ctx: ctx, transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
					called = true
					if req.Context() != ctx {
						t.Fatal("scan context not propagated")
					}
					return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}"))}, nil
				})}
				request, _ := http.NewRequest(method, "https://cluster/api"+query, nil)
				_, err := transport.RoundTrip(request)
				if query == "" {
					if err == nil || called {
						t.Fatal("unsafe mutation reached transport")
					}
				} else if err != nil || !called {
					t.Fatalf("dry run rejected: %v", err)
				}
			})
		}
	}
}
