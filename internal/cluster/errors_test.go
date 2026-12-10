package cluster

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"testing"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

type timeoutErr struct{}

func (timeoutErr) Error() string   { return "i/o timeout" }
func (timeoutErr) Timeout() bool   { return true }
func (timeoutErr) Temporary() bool { return true }

func TestFriendly(t *testing.T) {
	forbidden := apierrors.NewForbidden(schema.GroupResource{}, "", errors.New(`User "alice" cannot get path "/openapi/v3"`))
	unauthorized := apierrors.NewUnauthorized("token expired")
	unknown := errors.New("something else")

	tests := []struct {
		name string
		err  error
		want string // prefix; empty means unchanged
	}{
		{"nil", nil, ""},
		{
			"unreachable", &url.Error{Op: "Get", URL: "https://10.0.0.1:6443/api?timeout=30s", Err: errors.New("connect: connection refused")},
			"cannot reach the cluster at 10.0.0.1:6443: connect: connection refused",
		},
		{
			"timeout", &url.Error{Op: "Get", URL: "https://10.0.0.1:6443/api", Err: timeoutErr{}},
			"the cluster at 10.0.0.1:6443 did not answer in time",
		},
		{"forbidden", fmt.Errorf("listing: %w", forbidden), "the cluster denied access: "},
		{"unauthorized", unauthorized, "the cluster denied access: "},
		{"unknown stays", unknown, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Friendly(tt.err)
			switch {
			case tt.err == nil:
				if got != nil {
					t.Fatalf("got %v", got)
				}
			case tt.want == "":
				if got != tt.err { //nolint:errorlint // identity is the point: unknown errors pass through
					t.Fatalf("expected the original error, got %v", got)
				}
			default:
				if !strings.HasPrefix(got.Error(), tt.want) || strings.Contains(got.Error(), "\n") {
					t.Fatalf("message = %q, want prefix %q", got, tt.want)
				}
				if !errors.Is(got, tt.err) {
					t.Error("original error must stay reachable with errors.Is")
				}
			}
		})
	}
}

func TestFriendlyIsIdempotent(t *testing.T) {
	first := Friendly(&url.Error{Op: "Get", URL: "https://h:1/api", Err: errors.New("refused")})
	if second := Friendly(first); !errors.Is(second, first) {
		t.Fatalf("second = %v", second)
	}
}

func TestErrorHandlerWritesToLog(t *testing.T) {
	var buf bytes.Buffer
	errorHandler(&buf)(context.Background(), errors.New("cache write failed"), "refreshing")
	if got := buf.String(); got != "client-go: refreshing: cache write failed\n" {
		t.Fatalf("log = %q", got)
	}
}
