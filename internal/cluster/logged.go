package cluster

import (
	"context"
	"fmt"
	"io"
	"time"
)

// Logged wraps src and writes the duration and outcome of every call to w,
// for the debug log (never to the screen).
func Logged(src Source, w io.Writer) Source { return &logged{Source: src, w: w} }

type logged struct {
	Source
	w io.Writer
}

func (l *logged) logf(start time.Time, format string, a ...any) {
	_, _ = fmt.Fprintf(l.w, "%s %s (%v)\n", start.Format("15:04:05.000"), fmt.Sprintf(format, a...), time.Since(start).Round(time.Millisecond))
}

func (l *logged) Discover(ctx context.Context) (Discovery, []GroupFailure, error) {
	start := time.Now()
	d, failures, err := l.Source.Discover(ctx)
	l.logf(start, "discover: %d resources, %d failed group-versions, error: %v", len(d.Resources), len(failures), err)
	for _, f := range failures {
		l.logf(start, "discover: %s unavailable: %s", f.GroupVersion, f.Reason)
	}
	return d, failures, err
}

func (l *logged) OpenAPI(ctx context.Context, groupVersion string) ([]byte, error) {
	start := time.Now()
	data, err := l.Source.OpenAPI(ctx, groupVersion)
	l.logf(start, "openapi %s: %d bytes, error: %v", groupVersion, len(data), err)
	return data, err
}
