package cluster

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestLoggedWritesTimingsAndErrors(t *testing.T) {
	var buf bytes.Buffer
	src := Logged(NewFixture(testdata), &buf)

	if src.Context() != "fixture" {
		t.Errorf("context = %q", src.Context())
	}
	if _, _, err := src.Discover(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := src.OpenAPI(context.Background(), "apps/v1"); err != nil {
		t.Fatal(err)
	}
	if _, err := src.OpenAPI(context.Background(), "nope.io/v1"); err == nil {
		t.Fatal("expected an error")
	}

	log := buf.String()
	for _, want := range []string{
		"discover: ", " resources, 1 failed group-versions, error: <nil>",
		"discover: metrics.k8s.io/v1beta1 unavailable: ",
		"openapi apps/v1: ", " bytes, error: <nil>",
		`openapi nope.io/v1: 0 bytes, error: no recorded OpenAPI document for "nope.io/v1"`,
	} {
		if !strings.Contains(log, want) {
			t.Errorf("log lacks %q:\n%s", want, log)
		}
	}
	if n := strings.Count(log, "\n"); n != 4 {
		t.Errorf("%d log lines:\n%s", n, log)
	}
}
