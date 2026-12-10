package cluster

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"regexp"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/client-go/tools/clientcmd"
)

// UserError carries a one-line message that is safe to show as is.
type UserError struct {
	Message string
	Err     error
}

func (e *UserError) Error() string { return e.Message }

func (e *UserError) Unwrap() error { return e.Err }

// ErrNotServed is what errors.Is finds in the error of an OpenAPI request
// for a group-version the cluster does not serve, as opposed to a failure
// of the connection or of the request.
var ErrNotServed = errors.New("group-version not served")

// notServedError is ErrNotServed with the message to show.
type notServedError struct{ msg string }

func (e *notServedError) Error() string { return e.msg }

func (e *notServedError) Is(target error) bool { return target == ErrNotServed }

// Friendly turns the errors of kubeconfig loading and cluster calls into a
// UserError with a single readable line (REQ-001). Unknown errors are
// returned unchanged. Messages never contain credentials.
func Friendly(err error) error {
	if err == nil {
		return nil
	}
	var ue *UserError
	if errors.As(err, &ue) {
		return err
	}
	wrap := func(format string, a ...any) error {
		return &UserError{Message: fmt.Sprintf(format, a...), Err: err}
	}

	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return wrap("the cluster did not answer in time")
	case isEmptyConfig(err):
		return wrap("no kubeconfig found: use --kubeconfig, set $KUBECONFIG or create ~/.kube/config")
	case clientcmd.IsContextNotFound(err), contextMissing.MatchString(err.Error()):
		return wrap("unknown kubeconfig context %q: pick one from `kubectl config get-contexts`", contextName(err))
	}

	var pathErr *fs.PathError
	if errors.As(err, &pathErr) && errors.Is(err, fs.ErrNotExist) {
		return wrap("kubeconfig file not found: %s", pathErr.Path)
	}
	if apierrors.IsUnauthorized(err) || apierrors.IsForbidden(err) {
		var status apierrors.APIStatus
		msg := "access denied"
		if errors.As(err, &status) && status.Status().Message != "" {
			msg = status.Status().Message
		}
		return wrap("the cluster denied access: %s", msg)
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		host := urlErr.URL
		if u, perr := url.Parse(urlErr.URL); perr == nil && u.Host != "" {
			host = u.Host
		}
		if urlErr.Timeout() {
			return wrap("the cluster at %s did not answer in time", host)
		}
		return wrap("cannot reach the cluster at %s: %v", host, urlErr.Err)
	}
	return err
}

// isEmptyConfig walks the chain because clientcmd.IsEmptyConfig does not
// unwrap.
func isEmptyConfig(err error) bool {
	for e := err; e != nil; e = errors.Unwrap(e) {
		if clientcmd.IsEmptyConfig(e) {
			return true
		}
	}
	return false
}

var (
	contextMissing  = regexp.MustCompile(`context "([^"]+)" does not exist`)
	contextNotFound = regexp.MustCompile(`specified context: (\S+)`)
)

func contextName(err error) string {
	msg := err.Error()
	for _, re := range []*regexp.Regexp{contextMissing, contextNotFound} {
		if m := re.FindStringSubmatch(msg); m != nil {
			return m[1]
		}
	}
	return ""
}
