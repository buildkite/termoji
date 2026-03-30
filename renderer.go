// Package termoji renders Buildkite and standard emoji in terminal output.
//
// Standard emoji aliases are rendered as Unicode code points via
// github.com/kyokomi/emoji/v2. Buildkite custom emoji are rendered as inline
// images when the terminal supports the iTerm2 image protocol, and otherwise
// left in their original :name: form.
package termoji

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kyokomi/emoji/v2"
)

const (
	buildkiteEmojiIndexURL = "https://raw.githubusercontent.com/buildkite/emojis/main/img-buildkite-64.json"
	emojiBaseURL           = "https://raw.githubusercontent.com/buildkite/emojis/main/"
	defaultHTTPTimeout     = 10 * time.Second
	customEmojiColumns     = 2
	customEmojiRows        = 1
)

var emojiPattern = regexp.MustCompile(`:[[:alnum:]_.+-]+:`)

// Options configures a Renderer.
type Options struct {
	// CacheDir is where downloaded emoji catalogues and images are stored.
	// If empty, the user's cache directory is used.
	CacheDir string

	// HTTPClient is used for downloading emoji catalogues and images.
	// If nil, a client with a short timeout is used.
	HTTPClient *http.Client

	// TermProgram overrides TERM_PROGRAM detection. If empty, TERM_PROGRAM is
	// read from the environment when the renderer is created.
	TermProgram string

	// Term overrides TERM detection. If empty, TERM is read from the
	// environment when the renderer is created.
	Term string
}

// Renderer expands :emoji: tokens in terminal output.
type Renderer struct {
	cache       *cache
	termProgram string
	term        string

	buildkiteMu sync.RWMutex

	buildkite        map[string]buildkiteEmoji
	nextKittyImageID atomic.Uint32
}

// New creates a Renderer with the supplied options.
func New(opts Options) (*Renderer, error) {
	cacheDir := opts.CacheDir
	if cacheDir == "" {
		var err error
		cacheDir, err = defaultCacheDir()
		if err != nil {
			return nil, err
		}
	}

	httpClient := opts.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultHTTPTimeout}
	}

	termProgram := opts.TermProgram
	if termProgram == "" {
		termProgram = os.Getenv("TERM_PROGRAM")
	}

	term := opts.Term
	if term == "" {
		term = os.Getenv("TERM")
	}

	return &Renderer{
		cache:       &cache{dir: cacheDir, httpClient: httpClient},
		termProgram: termProgram,
		term:        term,
	}, nil
}

// Render expands :emoji: tokens in text.
func (r *Renderer) Render(text string) string {
	if !strings.Contains(text, ":") {
		return text
	}

	return emojiPattern.ReplaceAllStringFunc(text, func(token string) string {
		if emoji, ok := r.buildkiteEmoji(tokenName(token)); ok {
			return r.renderBuildkite(token, emoji)
		}

		if unicode, ok := emoji.CodeMap()[token]; ok {
			return unicode
		}

		if unicode := emoji.Emojize(token); unicode != token {
			return unicode
		}

		return token
	})
}

// Writer returns a buffered writer that renders emoji a line at a time.
func (r *Renderer) Writer(dst io.Writer) *Writer {
	return &Writer{dst: dst, renderer: r}
}

func (r *Renderer) buildkiteEmoji(name string) (buildkiteEmoji, bool) {
	if !r.ensureBuildkiteLoaded() {
		return buildkiteEmoji{}, false
	}

	r.buildkiteMu.RLock()
	defer r.buildkiteMu.RUnlock()

	emoji, ok := r.buildkite[name]
	return emoji, ok
}

func (r *Renderer) ensureBuildkiteLoaded() bool {
	r.buildkiteMu.RLock()
	loaded := r.buildkite != nil
	r.buildkiteMu.RUnlock()
	if loaded {
		return true
	}

	r.buildkiteMu.Lock()
	defer r.buildkiteMu.Unlock()
	if r.buildkite != nil {
		return true
	}

	var buildkiteIndex []buildkiteEmoji
	if err := r.cache.getJSON(buildkiteEmojiIndexURL, &buildkiteIndex); err != nil {
		return false
	}

	r.buildkite = map[string]buildkiteEmoji{}

	for _, emoji := range buildkiteIndex {
		r.buildkite[emoji.Name] = emoji
		for _, alias := range emoji.Aliases {
			r.buildkite[alias] = emoji
		}
	}

	return true
}

func (r *Renderer) renderBuildkite(token string, emoji buildkiteEmoji) string {
	if supportsITermInlineImages(r.termProgram) {
		image, err := r.cache.get(emojiBaseURL + emoji.Image)
		if err != nil {
			return token
		}

		return renderITerm2Image(image)
	}

	if supportsKittyGraphics(r.termProgram, r.term) {
		if !strings.HasSuffix(strings.ToLower(emoji.Image), ".png") {
			return token
		}

		image, err := r.cache.get(emojiBaseURL + emoji.Image)
		if err != nil {
			return token
		}

		return r.renderKittyImage(image)
	}

	return token
}

func defaultCacheDir() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil {
		return "", fmt.Errorf("user cache dir: %w", err)
	}

	return filepath.Join(dir, "termoji"), nil
}

func tokenName(token string) string {
	return strings.Trim(token, ":")
}

func renderITerm2Image(image []byte) string {
	encoded := base64.StdEncoding.EncodeToString(image)
	return fmt.Sprintf("\x1b]1337;File=inline=1;width=%d;height=%d;preserveAspectRatio=1:%s\a", customEmojiColumns, customEmojiRows, encoded)
}

func (r *Renderer) renderKittyImage(image []byte) string {
	return renderKittyImageWithID(image, r.allocateKittyImageID())
}

func renderKittyImageWithID(image []byte, imageID uint32) string {
	const chunkSize = 4096

	encoded := base64.StdEncoding.EncodeToString(image)
	var b strings.Builder

	for i := 0; i < len(encoded); i += chunkSize {
		end := min(i+chunkSize, len(encoded))
		more := 0
		if end < len(encoded) {
			more = 1
		}

		if i == 0 {
			fmt.Fprintf(&b, "\x1b_Ga=T,U=1,C=1,i=%d,f=100,c=%d,r=%d,q=2,m=%d;%s\x1b\\", imageID, customEmojiColumns, customEmojiRows, more, encoded[i:end])
			continue
		}

		fmt.Fprintf(&b, "\x1b_Gq=2,m=%d;%s\x1b\\", more, encoded[i:end])
	}

	b.WriteString(renderKittyPlaceholders(imageID))
	return b.String()
}

func renderKittyPlaceholders(imageID uint32) string {
	var b strings.Builder
	for column := 0; column < customEmojiColumns; column++ {
		b.WriteString(renderKittyPlaceholderCell(imageID, 0, column))
	}
	return b.String()
}

func renderKittyPlaceholderCell(imageID uint32, row, column int) string {
	red := (imageID >> 16) & 0xFF
	green := (imageID >> 8) & 0xFF
	blue := imageID & 0xFF

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm\U0010EEEE%s%s\x1b[39m", red, green, blue, kittyRowDiacritic(row), kittyColumnDiacritic(column))
}

func kittyRowDiacritic(row int) string {
	return kittyPositionDiacritic(row)
}

func kittyColumnDiacritic(column int) string {
	return kittyPositionDiacritic(column)
}

func kittyPositionDiacritic(position int) string {
	return string(rune(0x0305 + position*8))
}

func (r *Renderer) allocateKittyImageID() uint32 {
	const maxKittyImageID = 0xFFFFFF

	imageID := r.nextKittyImageID.Add(1)
	if imageID <= maxKittyImageID {
		return imageID
	}

	return ((imageID - 1) % maxKittyImageID) + 1
}

func supportsITermInlineImages(termProgram string) bool {
	return termProgram == "iTerm.app"
}

func supportsKittyGraphics(termProgram, term string) bool {
	switch termProgram {
	case "ghostty", "WarpTerminal":
		return true
	}

	return strings.Contains(term, "kitty") || strings.Contains(term, "ghostty")
}

type cache struct {
	dir        string
	httpClient *http.Client
}

func (c *cache) getJSON(url string, into any) error {
	body, err := c.get(url)
	if err != nil {
		return err
	}

	if err := json.Unmarshal(body, into); err != nil {
		return fmt.Errorf("decode %q: %w", url, err)
	}

	return nil
}

func (c *cache) get(url string) ([]byte, error) {
	if !strings.HasPrefix(url, emojiBaseURL) {
		return nil, fmt.Errorf("unsupported emoji URL %q", url)
	}

	cachePath := filepath.Join(c.dir, filepath.FromSlash(strings.TrimPrefix(url, emojiBaseURL)))

	body, err := os.ReadFile(cachePath)
	if err == nil {
		return body, nil
	}

	response, err := c.httpClient.Get(url)
	if err != nil {
		return nil, fmt.Errorf("download %q: %w", url, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %q: unexpected status %s", url, response.Status)
	}

	body, err = io.ReadAll(response.Body)
	if err != nil {
		return nil, fmt.Errorf("read %q: %w", url, err)
	}

	if err := os.MkdirAll(filepath.Dir(cachePath), 0o700); err != nil {
		return body, nil
	}

	if err := os.WriteFile(cachePath, body, 0o600); err != nil {
		return body, nil
	}

	return body, nil
}

type buildkiteEmoji struct {
	Name     string   `json:"name"`
	Image    string   `json:"image"`
	Category string   `json:"category"`
	Aliases  []string `json:"aliases"`
}
