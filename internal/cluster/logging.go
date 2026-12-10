package cluster

import (
	"context"
	"fmt"
	"io"

	"k8s.io/apimachinery/pkg/util/runtime"
	"k8s.io/klog/v2"
)

// RedirectClientErrors sends the error reports of client-go, which would
// otherwise go to stderr and garble the terminal UI, to w (a debug log file
// or io.Discard).
func RedirectClientErrors(w io.Writer) {
	runtime.ErrorHandlers = []runtime.ErrorHandler{errorHandler(w)}
	klog.LogToStderr(false)
	klog.SetOutput(w)
}

func errorHandler(w io.Writer) runtime.ErrorHandler {
	return func(_ context.Context, err error, msg string, _ ...any) {
		_, _ = fmt.Fprintf(w, "client-go: %s: %v\n", msg, err)
	}
}
