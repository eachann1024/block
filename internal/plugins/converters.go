package plugins

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"time"
	"unicode/utf8"

	"block/internal/plugins/wasmrt"
)

const PermConvert Permission = "files:convert"
const MaxConversionBytes = 32 << 20

type ConverterContrib struct {
	ID        string        `json:"id"`
	Kind      string        `json:"kind"`
	Extension string        `json:"extension"`
	Entry     string        `json:"entry"`
	Title     LocalizedText `json:"title"`
}

var formatExtension = regexp.MustCompile(`^[a-z0-9]{1,16}$`)

func (c ConverterContrib) validate() error {
	switch c.Kind {
	case "export", "import", "image", "thumbnail":
	default:
		return fmt.Errorf("invalid converter kind %q", c.Kind)
	}
	if !formatExtension.MatchString(c.Extension) {
		return errors.New("converter extension must be lowercase without dot")
	}
	_, err := wasmrt.ValidateEntryPath(c.Entry, ".js", ".mjs")
	return err
}

type Converter struct {
	ConverterContrib
	PluginID, Label         string
	root                    string
	revision, notebookEpoch uint64
	installed               time.Time
	sup                     *Supervisor
}

func (s *Supervisor) Converters() []Converter {
	if s == nil {
		return nil
	}
	loc, root := s.Locale(), s.NotebookRoot()
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.wasmEngine == nil || s.stopping {
		return nil
	}
	rev, epoch := s.ContributionRevision(), s.notebookEpoch.Load()
	var out []Converter
	for i := range s.installed {
		a := &s.installed[i]
		if !s.notebookSelectedLocked(a.Manifest.ID, root, root) || s.replacingID == a.Manifest.ID || !a.Enabled || a.NeedsUpdate || a.Manifest.Contributes == nil || !a.Manifest.HasDeclaredPermission(PermConvert) {
			continue
		}
		for _, c := range a.Manifest.Contributes.Converters {
			if s.hidden(a.Manifest.ID, "converters", c.ID) {
				continue
			}
			out = append(out, Converter{
				ConverterContrib: c, PluginID: a.Manifest.ID, Label: c.Title.Resolve(loc),
				root: root, revision: rev, notebookEpoch: epoch, installed: a.InstalledAt, sup: s,
			})
		}
	}
	return out
}

func (c Converter) enabledDir() string {
	if c.sup == nil || c.root != c.sup.NotebookRoot() || c.sup.ContributionRevision() != c.revision || c.sup.notebookEpoch.Load() != c.notebookEpoch ||
		!c.sup.PluginHasPermission(c.PluginID, PermConvert) || c.sup.hidden(c.PluginID, "converters", c.ID) {
		return ""
	}
	c.sup.mu.RLock()
	unavailable := !c.sup.notebookSelectedLocked(c.PluginID, c.root, c.root) || c.sup.stopping || c.sup.replacingID == c.PluginID
	c.sup.mu.RUnlock()
	if unavailable {
		return ""
	}
	app, ok := c.sup.GetInstalled(c.PluginID)
	if ok && app.Enabled && !app.NeedsUpdate && app.InstalledAt.Equal(c.installed) && app.Manifest.HasDeclaredPermission(PermConvert) && app.Manifest.Contributes != nil {
		for _, spec := range app.Manifest.Contributes.Converters {
			if spec == c.ConverterContrib {
				return app.InstallDir
			}
		}
	}
	return ""
}

func (c Converter) Enabled() bool { return c.enabledDir() != "" }

// AllowsFiles performs the disk identity check on workers. The selected
// notebook and any explicitly picked file must both permit the operation.
func (c Converter) AllowsFiles(paths ...string) bool {
	if !c.Enabled() || !c.sup.PluginNotebookAllowed(c.PluginID, c.root) {
		return false
	}
	for _, path := range paths {
		if path != "" {
			allowed, _ := c.sup.BindFileAccess(c.PluginID, path)
			if !allowed() {
				return false
			}
		}
	}
	return c.Enabled()
}

// ExportScope supplies the host with the notebook boundaries of this
// converter. Neither path nor the registry is sent to the plugin.
func (c Converter) ExportScope() (string, []string, bool) {
	if c.Kind != "export" || !c.AllowsFiles() {
		return "", nil, false
	}
	return c.root, c.sup.Notebooks(), c.Enabled()
}

type ConversionStream struct {
	Name   string    `json:"name"`
	Size   int64     `json:"size"`
	Reader io.Reader `json:"-"`
	Path   string    `json:"-"`
}

type Conversion struct {
	Markdown string             `json:"markdown,omitempty"`
	Version  string             `json:"version,omitempty"`
	Size     int                `json:"size,omitempty"`
	Files    []ConversionStream `json:"files"`
}

type ConversionResult struct {
	Data        []byte                                          `json:"data"`
	Documents   conversionList[struct{ Name, Markdown string }] `json:"documents"`
	Attachments conversionList[struct {
		Name string
		Data []byte
	}] `json:"attachments"`
	Warnings conversionList[string] `json:"warnings"`
}

// Each line is a complete base64 chunk. A short read fails the whole
// conversion; no partial note, attachment or output is silently accepted.
type conversionReader struct {
	allowed func() bool
	line    *bytes.Reader
	files   []ConversionStream
	index   int
	buf     [48 << 10]byte
}

func (r *conversionReader) Read(p []byte) (int, error) {
	if !r.allowed() {
		return 0, context.Canceled
	}
	for r.line.Len() == 0 {
		if r.index >= len(r.files) {
			return 0, io.EOF
		}
		f := &r.files[r.index]
		if f.Size == 0 {
			r.index++
			continue
		}
		n, err := io.ReadFull(f.Reader, r.buf[:min(f.Size, int64(len(r.buf)))])
		if err != nil {
			return 0, io.ErrUnexpectedEOF
		}
		if !r.allowed() {
			return 0, context.Canceled
		}
		f.Size -= int64(n)
		line := fmt.Sprintf("{\"index\":%d,\"data\":\"%s\"}\n", r.index, base64.StdEncoding.EncodeToString(r.buf[:n]))
		r.line = bytes.NewReader([]byte(line))
	}
	return r.line.Read(p)
}

func (c Converter) Run(ctx context.Context, in Conversion) (ConversionResult, error) {
	var out ConversionResult
	dir := c.enabledDir()
	if ctx.Err() != nil || dir == "" || len(in.Files) > 64 || len(in.Markdown) > 4<<20 {
		return out, errors.New("conversion unavailable")
	}
	work, stop := c.sup.localWorkContext(ctx, c.revision)
	defer stop()
	ctx = work
	left := int64(MaxConversionBytes - len(in.Markdown))
	for _, f := range in.Files {
		if f.Path != "" && !c.AllowsFiles(f.Path) || f.Size < 0 || f.Size > left || f.Reader == nil || len(f.Name) > 4096 {
			return out, errors.New("invalid conversion input")
		}
		left -= f.Size
	}
	if !c.AllowsFiles() {
		return out, errNotebookAccess
	}
	if in.Files == nil {
		in.Files = []ConversionStream{}
	}
	head, err := json.Marshal(struct {
		Conversion
		Kind      string `json:"kind"`
		Extension string `json:"extension"`
	}{in, c.Kind, c.Extension})
	if err != nil {
		return out, err
	}
	stream := &conversionReader{
		allowed: func() bool { return ctx.Err() == nil && c.Enabled() },
		line:    bytes.NewReader(append(head, '\n')),
		files:   append([]ConversionStream(nil), in.Files...),
	}
	timeout, limit := 10*time.Second, int64(8<<20)
	if c.Kind == "thumbnail" {
		timeout, limit = time.Second, 128<<10
	}
	if c.Kind == "image" {
		timeout = 750 * time.Millisecond
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw, err := c.sup.wasmEngine.Convert(ctx, dir, c.Entry, stream, limit)
	if err != nil || !c.AllowsFiles() || !utf8.Valid(raw) || hasUnpairedSurrogateEscape(raw) {
		return out, errors.New("conversion failed")
	}
	if err = json.Unmarshal(raw, &out); err != nil || ctx.Err() != nil || !c.Enabled() || len(out.Documents)+len(out.Attachments) > 128 || len(out.Warnings) > 32 {
		return ConversionResult{}, errors.New("invalid conversion result")
	}
	return out, nil
}

// Enforce the item bound while decoding. A small JSON payload can otherwise
// expand into millions of empty attachment or document structs.
type conversionList[T any] []T

func (list *conversionList[T]) UnmarshalJSON(raw []byte) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	if t, err := d.Token(); err != nil || t != json.Delim('[') {
		return errors.New("expected list")
	}
	for d.More() {
		if len(*list) >= 128 {
			return errors.New("too many conversion items")
		}
		var value T
		if err := d.Decode(&value); err != nil {
			return err
		}
		*list = append(*list, value)
	}
	_, err := d.Token()
	return err
}
