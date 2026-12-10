package tui

import (
	"context"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/ninlil/kubectl-curio/internal/catalog"
	"github.com/ninlil/kubectl-curio/internal/cluster"
	"github.com/ninlil/kubectl-curio/internal/crd"
	"github.com/ninlil/kubectl-curio/internal/edit"
	"github.com/ninlil/kubectl-curio/internal/schema"
)

// requestTimeout bounds one discovery or document request.
const requestTimeout = 60 * time.Second

// discoveredMsg is the result of resource discovery.
type discoveredMsg struct {
	discovery cluster.Discovery
	failures  []cluster.GroupFailure
	err       error
}

// openRequest says which resource to open and how.
type openRequest struct {
	entry        catalog.Entry
	path         []string // field path to open the tree at
	alternatives []catalog.Entry
	fromArgs     bool // given on the command line, so failures end the program
}

// docLoadedMsg is the result of fetching a group-version's OpenAPI document.
type docLoadedMsg struct {
	req openRequest
	doc *schema.Document
	err error
}

// backgroundTimeoutMsg ends the wait for the terminal background color.
type backgroundTimeoutMsg struct{}

// backgroundGrace is how long a finished discovery waits for the background
// color; without a reply the theme stays dark.
const backgroundGrace = 100 * time.Millisecond

// backgroundWait starts the grace period. Tests replace it, because a tick
// command sleeps before it delivers its message.
var backgroundWait = func() tea.Cmd {
	return tea.Tick(backgroundGrace, func(time.Time) tea.Msg { return backgroundTimeoutMsg{} })
}

func discoverCmd(ctx context.Context, src cluster.Source) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		d, failures, err := src.Discover(ctx)
		return discoveredMsg{discovery: d, failures: failures, err: err}
	}
}

func loadDocCmd(ctx context.Context, src cluster.Source, req openRequest) tea.Cmd {
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(ctx, requestTimeout)
		defer cancel()
		gv := req.entry.GroupVersion()
		data, err := src.OpenAPI(ctx, gv)
		if err != nil {
			return docLoadedMsg{req: req, err: err}
		}
		doc, err := schema.Parse(data)
		return docLoadedMsg{req: req, doc: doc, err: err}
	}
}

// editDocMsg is the result of fetching the OpenAPI document of the edited
// object's group-version.
type editDocMsg struct {
	apiVersion string
	doc        *schema.Document
	err        error
	newFile    *catalog.Resolution // the resource of a new file's skeleton
}

func loadEditDocCmd(ctx context.Context, src cluster.Source, apiVersion string) tea.Cmd {
	return func() tea.Msg {
		doc, err := LoadDocument(ctx, src, apiVersion)
		return editDocMsg{apiVersion: apiVersion, doc: doc, err: err}
	}
}

// objDocMsg is a document loaded in the background for the other objects of
// the file.
type objDocMsg struct {
	apiVersion string
	doc        *schema.Document
	err        error
}

func loadObjDocCmd(ctx context.Context, src cluster.Source, apiVersion string) tea.Cmd {
	return func() tea.Msg {
		doc, err := LoadDocument(ctx, src, apiVersion)
		return objDocMsg{apiVersion: apiVersion, doc: doc, err: err}
	}
}

// loadNewDocCmd fetches the document of the resource of a new file.
func loadNewDocCmd(ctx context.Context, src cluster.Source, res catalog.Resolution) tea.Cmd {
	return func() tea.Msg {
		gv := res.Entry.GroupVersion()
		doc, err := LoadDocument(ctx, src, gv)
		return editDocMsg{apiVersion: gv, doc: doc, err: err, newFile: &res}
	}
}

// LoadDocument reads and parses the OpenAPI document of an apiVersion, for
// the editor and for --check.
func LoadDocument(ctx context.Context, src cluster.Source, apiVersion string) (*schema.Document, error) {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	data, err := src.OpenAPI(ctx, apiVersion)
	if err != nil {
		return nil, err
	}
	return schema.Parse(data)
}

// afterSave is what happens once a save succeeded.
type afterSave int

const (
	afterNone afterSave = iota
	afterQuit
)

// diskCheckedMsg says whether the edited file changed on disk; it starts
// the questions before a save.
type diskCheckedMsg struct {
	changed bool
	err     error
	errors  int    // errors of the file, see Workspace.ErrorCount
	summary string // where they are, see Workspace.ErrorSummary
	then    afterSave
}

// savedMsg is the result of writing the edited file.
type savedMsg struct {
	job  *edit.SaveJob
	err  error
	then afterSave
}

// reloadedMsg is the file read again.
type reloadedMsg struct {
	ws      *edit.Workspace
	err     error
	changed []string                    // the group-versions whose CRD schemas changed
	docs    map[string]*schema.Document // those of changed that could be loaded
	note    string                      // what is wrong with the CRDs of the file
}

func diskCheckCmd(c edit.DiskCheck, errors int, summary string, then afterSave) tea.Cmd {
	return func() tea.Msg {
		changed, err := c.Changed()
		return diskCheckedMsg{changed: changed, err: err, errors: errors, summary: summary, then: then}
	}
}

func saveCmd(job *edit.SaveJob, then afterSave) tea.Cmd {
	return func() tea.Msg { return savedMsg{job: job, err: job.Write(), then: then} }
}

// reloadCmd reads the file again. With CRD schemas it also gives them the
// CRDs of the file and loads the documents of the group-versions that
// changed, so the objects can be bound at once.
func reloadCmd(ctx context.Context, path string, schemas *crd.Source, src cluster.Source) tea.Cmd {
	return func() tea.Msg {
		ws, err := edit.Open(path)
		msg := reloadedMsg{ws: ws, err: err}
		if err != nil || schemas == nil {
			return msg
		}
		crds, perr := crd.ParseTexts(ws.CRDSources())
		msg.changed = schemas.SetFile(crds)
		msg.note = crd.Note(perr, schemas.Warnings())
		msg.docs = make(map[string]*schema.Document)
		for _, gv := range msg.changed {
			if doc, lerr := LoadDocument(ctx, src, gv); lerr == nil {
				msg.docs[gv] = doc
			}
		}
		return msg
	}
}
