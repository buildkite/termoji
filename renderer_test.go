package termoji

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestRenderStandardEmojiUsesKyokomiFallback(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[]`,
	})

	got := renderer.Render("A :wave: with :pizza: and :+1: from :flag-au:")
	want := "A 👋 with 🍕 and 👍 from 🇦🇺"
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestRenderPlainTextDoesNotLoadBuildkiteCatalogue(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{})

	got := renderer.Render("plain text")
	want := "plain text"
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestRenderBuildkiteEmojiUsesITermInlineImages(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[
			{"name":"buildkite","image":"img-buildkite-64/buildkite.png","aliases":["bk"]}
		]`,
		emojiBaseURL + "img-buildkite-64/buildkite.png": "pngdata",
	}, withTermProgram("iTerm.app"))

	got := renderer.Render("Status :buildkite:")
	want := "Status " + renderITerm2Image([]byte("pngdata"))
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestRenderBuildkiteAliasWithDot(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[
			{"name":"quay","image":"img-buildkite-64/quay.png","aliases":["quay.io"]}
		]`,
		emojiBaseURL + "img-buildkite-64/quay.png": "pngdata",
	}, withTermProgram("iTerm.app"))

	got := renderer.Render("Status :quay.io:")
	want := "Status " + renderITerm2Image([]byte("pngdata"))
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestRenderBuildkiteEmojiUsesKittyGraphicsProtocol(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[
			{"name":"buildkite","image":"img-buildkite-64/buildkite.png","aliases":["bk"]}
		]`,
		emojiBaseURL + "img-buildkite-64/buildkite.png": "pngdata",
	}, withTermProgram("ghostty"), withTerm("xterm-ghostty"))

	got := renderer.Render("Status :buildkite:")
	want := "Status " + renderKittyImageWithID([]byte("pngdata"), 1)
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestRenderBuildkiteGIFLeavesTokenOnKittyTerminals(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[
			{"name":"partyparrot","image":"img-buildkite-64/partyparrot.gif","aliases":[]}
		]`,
		emojiBaseURL + "img-buildkite-64/partyparrot.gif": "gifdata",
	}, withTermProgram("ghostty"), withTerm("xterm-ghostty"))

	got := renderer.Render("Status :partyparrot:")
	want := "Status :partyparrot:"
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestRenderLeavesBuildkiteAliasUnchangedOutsideSupportedTerminals(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[
			{"name":"buildkite","image":"img-buildkite-64/buildkite.png","aliases":["bk"]}
		]`,
	}, withTermProgram("Terminal"), withTerm("xterm-256color"))

	got := renderer.Render("Status :bk:")
	want := "Status :bk:"
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestWriterRendersCompleteLinesAndFlushesTail(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[]`,
	})

	var output bytes.Buffer
	writer := renderer.Writer(&output)

	if _, err := writer.Write([]byte(":wave:\nhel")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	if _, err := writer.Write([]byte("lo :wave:")); err != nil {
		t.Fatalf("Write() error = %v", err)
	}

	if err := writer.Flush(); err != nil {
		t.Fatalf("Flush() error = %v", err)
	}

	got := output.String()
	want := "👋\nhello 👋"
	if got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestWriterRetainsLineAfterDownstreamError(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{
		buildkiteEmojiIndexURL: `[]`,
	})

	dst := &failOnceWriter{fail: true}
	writer := renderer.Writer(dst)

	n, err := writer.Write([]byte(":wave:\n"))
	if err == nil {
		t.Fatal("Write() error = nil, want non-nil")
	}
	if n != 0 {
		t.Fatalf("Write() n = %d, want 0", n)
	}

	dst.fail = false
	n, err = writer.Write(nil)
	if err != nil {
		t.Fatalf("Write(nil) error = %v", err)
	}
	if n != 0 {
		t.Fatalf("Write(nil) n = %d, want 0", n)
	}

	if got, want := dst.buf.String(), "👋\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}

func TestRenderFallsBackToKyokomiWhenBuildkiteIndexUnavailable(t *testing.T) {
	renderer := newTestRenderer(t, testResponses{}, withBuildkiteIndexStatus(http.StatusInternalServerError))

	got := renderer.Render("Fallback :wave:")
	want := "Fallback 👋"
	if got != want {
		t.Fatalf("Render() = %q, want %q", got, want)
	}
}

func TestRenderRetriesBuildkiteCatalogueAfterTransientFailure(t *testing.T) {
	state := &testState{buildkiteIndexStatus: http.StatusInternalServerError}
	responses := testResponses{
		buildkiteEmojiIndexURL: `[
			{"name":"buildkite","image":"img-buildkite-64/buildkite.png","aliases":["bk"]}
		]`,
		emojiBaseURL + "img-buildkite-64/buildkite.png": "pngdata",
	}

	renderer, err := New(Options{
		CacheDir:    t.TempDir(),
		HTTPClient:  &http.Client{Transport: &testTransport{t: t, responses: responses, state: state}},
		TermProgram: "iTerm.app",
	})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	if got, want := renderer.Render("Status :buildkite:"), "Status :buildkite:"; got != want {
		t.Fatalf("first Render() = %q, want %q", got, want)
	}

	state.buildkiteIndexStatus = http.StatusOK

	got := renderer.Render("Status :buildkite:")
	want := "Status " + renderITerm2Image([]byte("pngdata"))
	if got != want {
		t.Fatalf("second Render() = %q, want %q", got, want)
	}
}

type testResponses map[string]string

type testOption func(*Options)

type testState struct {
	buildkiteIndexStatus int
}

func withTermProgram(termProgram string) testOption {
	return func(opts *Options) {
		opts.TermProgram = termProgram
	}
}

func withTerm(term string) testOption {
	return func(opts *Options) {
		opts.Term = term
	}
}

func withBuildkiteIndexStatus(status int) testOption {
	return func(opts *Options) {
		if transport, ok := opts.HTTPClient.Transport.(*testTransport); ok {
			transport.state.buildkiteIndexStatus = status
		}
	}
}

func newTestRenderer(t *testing.T, responses testResponses, opts ...testOption) *Renderer {
	t.Helper()

	state := &testState{buildkiteIndexStatus: http.StatusOK}

	options := Options{
		CacheDir:   t.TempDir(),
		HTTPClient: &http.Client{Transport: &testTransport{t: t, responses: responses, state: state}},
	}

	for _, opt := range opts {
		opt(&options)
	}

	renderer, err := New(options)
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}

	return renderer
}

type testTransport struct {
	t         *testing.T
	responses testResponses
	state     *testState
}

type failOnceWriter struct {
	fail bool
	buf  bytes.Buffer
}

func (w *failOnceWriter) Write(p []byte) (int, error) {
	if w.fail {
		return 0, fmt.Errorf("write failed")
	}

	return w.buf.Write(p)
}

func (tr *testTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	tr.t.Helper()

	if request.URL.String() == buildkiteEmojiIndexURL && tr.state.buildkiteIndexStatus != http.StatusOK {
		return &http.Response{
			StatusCode: tr.state.buildkiteIndexStatus,
			Status:     http.StatusText(tr.state.buildkiteIndexStatus),
			Body:       io.NopCloser(strings.NewReader("")),
			Header:     make(http.Header),
		}, nil
	}

	body, ok := tr.responses[request.URL.String()]
	if !ok {
		tr.t.Fatalf("unexpected request for %q", request.URL.String())
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Body:       io.NopCloser(strings.NewReader(body)),
		Header:     make(http.Header),
	}, nil
}

func TestRenderITerm2Image(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("pngdata"))
	got := renderITerm2Image([]byte("pngdata"))
	want := "\x1b]1337;File=inline=1;width=2;height=1;preserveAspectRatio=1:" + encoded + "\a"
	if got != want {
		t.Fatalf("renderITerm2Image() = %q, want %q", got, want)
	}
}

func TestRenderKittyImage(t *testing.T) {
	encoded := base64.StdEncoding.EncodeToString([]byte("pngdata"))
	got := renderKittyImageWithID([]byte("pngdata"), 42)
	want := "\x1b_Ga=T,U=1,C=1,i=42,f=100,c=2,r=1,q=2,m=0;" + encoded + "\x1b\\" + renderKittyPlaceholders(42)
	if got != want {
		t.Fatalf("renderKittyImage() = %q, want %q", got, want)
	}
}

func TestRenderKittyPlaceholders(t *testing.T) {
	got := renderKittyPlaceholders(42)
	want := "\x1b[38;2;0;0;42m\U0010EEEE\u0305\u0305\x1b[39m\x1b[38;2;0;0;42m\U0010EEEE\u0305\u030d\x1b[39m"
	if got != want {
		t.Fatalf("renderKittyPlaceholders() = %q, want %q", got, want)
	}
}
