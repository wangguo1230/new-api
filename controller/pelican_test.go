package controller

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractPelicanSVG(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		wantOK bool
	}{
		{
			name:   "plain svg",
			input:  `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><circle cx="10" cy="10" r="4"/></svg>`,
			wantOK: true,
		},
		{
			name:   "wrapped in markdown fence and text",
			input:  "Here you go:\n```svg\n<svg viewBox=\"0 0 400 300\"><rect width=\"10\" height=\"10\"/></svg>\n```",
			wantOK: true,
		},
		{
			name:   "script rejected",
			input:  `<svg viewBox="0 0 400 300"><script>alert(1)</script><circle r="4"/></svg>`,
			wantOK: false,
		},
		{
			name:   "event handler rejected",
			input:  `<svg viewBox="0 0 400 300"><rect width="10" height="10" onload="alert(1)"/></svg>`,
			wantOK: false,
		},
		{
			name:   "external href rejected",
			input:  `<svg viewBox="0 0 400 300"><image href="https://example.com/a.png"/></svg>`,
			wantOK: false,
		},
		{
			name:   "javascript href rejected",
			input:  `<svg viewBox="0 0 400 300"><a href="javascript:alert(1)"><text>x</text></a></svg>`,
			wantOK: false,
		},
		{
			name:   "foreignObject rejected",
			input:  `<svg viewBox="0 0 400 300"><foreignObject><div>x</div></foreignObject></svg>`,
			wantOK: false,
		},
		{
			name:   "no svg",
			input:  "I cannot draw that.",
			wantOK: false,
		},
		{
			name:   "truncated svg repaired",
			input:  `<svg viewBox="0 0 400 300"><circle r="4"/>`,
			wantOK: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := extractPelicanSVG(tc.input)
			if ok != tc.wantOK {
				t.Fatalf("extractPelicanSVG() ok = %v, want %v", ok, tc.wantOK)
			}
			if ok && !strings.HasPrefix(got, "<svg") {
				t.Fatalf("extracted value does not start with <svg: %q", got)
			}
		})
	}
}

func TestPelicanResponseText(t *testing.T) {
	body := []byte(`{"choices":[{"message":{"role":"assistant","content":"<svg></svg>"}}]}`)
	if got := pelicanResponseText(body); got != "<svg></svg>" {
		t.Fatalf("string content = %q", got)
	}
	parts := []byte(`{"choices":[{"message":{"content":[{"type":"text","text":"<svg>"},{"type":"text","text":"</svg>"}]}}]}`)
	if got := pelicanResponseText(parts); got != "<svg></svg>" {
		t.Fatalf("array content = %q", got)
	}
	if got := pelicanResponseText([]byte(`not json`)); got != "" {
		t.Fatalf("invalid body = %q", got)
	}
}

func TestPelicanModelSupported(t *testing.T) {
	for _, name := range []string{"gpt-4o", "claude-sonnet-4", "gemini-2.5-pro", "deepseek-chat", "gpt-4o-mini"} {
		if !pelicanModelSupported(name) {
			t.Fatalf("%s should be supported", name)
		}
	}
	for _, name := range []string{"text-embedding-3-small", "gpt-image-1", "whisper-1", "dall-e-3", ""} {
		if pelicanModelSupported(name) {
			t.Fatalf("%s should not be supported", name)
		}
	}
}

// A drawing without the SVG namespace is shown as a broken image, and one with
// an undeclared xlink prefix loses its animations. The stored answer must be
// repaired before it is served.
func TestNormalizePelicanSVG(t *testing.T) {
	const svgNamespace = `xmlns="http://www.w3.org/2000/svg"`
	const xlinkNamespace = `xmlns:xlink="http://www.w3.org/1999/xlink"`

	// The model omitted the SVG namespace: browsers refuse the image.
	repaired := normalizePelicanSVG(`<svg viewBox="0 0 10 10"><animate attributeName="x" to="9"/></svg>`)
	assert.Equal(t, `<svg viewBox="0 0 10 10" `+svgNamespace+`><animate attributeName="x" to="9"/></svg>`, repaired)

	// The model used xlink:href without declaring the prefix: add both.
	withXlink := normalizePelicanSVG(`<svg viewBox="0 0 10 10"><use xlink:href="#p"/></svg>`)
	assert.Equal(t, `<svg viewBox="0 0 10 10" `+svgNamespace+` `+xlinkNamespace+`><use xlink:href="#p"/></svg>`, withXlink)

	declared := `<svg ` + svgNamespace + ` ` + xlinkNamespace + ` viewBox="0 0 10 10"><use xlink:href="#p"/></svg>`
	assert.Equal(t, declared, normalizePelicanSVG(declared), "an existing declaration must not be repeated")

	// A self-closing root keeps the slash as the last character.
	selfClosing := normalizePelicanSVG(`<svg viewBox="0 0 10 10"/>`)
	assert.Equal(t, `<svg viewBox="0 0 10 10" `+svgNamespace+`/>`, selfClosing)

	// A ">" inside an attribute value must not end the root tag early.
	quoted := normalizePelicanSVG(`<svg data-note="a>b" viewBox="0 0 10 10"><rect width="1" height="1"/></svg>`)
	assert.Equal(t, `<svg data-note="a>b" viewBox="0 0 10 10" `+svgNamespace+`><rect width="1" height="1"/></svg>`, quoted)

	extracted, ok := extractPelicanSVG(`<svg viewBox="0 0 10 10"><animate xlink:href="#p" attributeName="x" to="9"/></svg>`)
	require.True(t, ok)
	assert.Contains(t, extracted, svgNamespace)
	assert.Contains(t, extracted, xlinkNamespace)

	// A raw "&" is invalid XML; predefined and numeric references are kept.
	assert.Equal(t,
		`<svg viewBox="0 0 10 10" `+svgNamespace+`><text>R&amp;B Zeus &amp; Hera &#38;</text></svg>`,
		normalizePelicanSVG(`<svg viewBox="0 0 10 10"><text>R&B Zeus &amp; Hera &#38;</text></svg>`))
	assert.Equal(t,
		`<svg viewBox="0 0 10 10" `+svgNamespace+`><text>A&amp;nbsp;B</text></svg>`,
		normalizePelicanSVG(`<svg viewBox="0 0 10 10"><text>A&nbsp;B</text></svg>`),
		"an undefined entity name is escaped, not kept")
}

// assertPelicanSVGWellFormed checks the repaired answer with a real XML parser,
// which is what a browser uses for an SVG loaded through an <img> tag.
func assertPelicanSVGWellFormed(t *testing.T, svg string) {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(svg))
	for {
		_, err := decoder.Token()
		if err == io.EOF {
			return
		}
		require.NoError(t, err, "repaired SVG must be valid XML: %s", svg)
	}
}

// GPT answers often arrive as a fenced full page with an XML prolog and a
// DOCTYPE. Claude answers often use an uppercase tag or skip the namespace.
// Both must survive extraction and come out as a single valid SVG.
func TestExtractPelicanSVGAnswerShapes(t *testing.T) {
	const svgNamespace = `xmlns="http://www.w3.org/2000/svg"`

	gpt := "Here is the drawing:\n```html\n" +
		`<?xml version="1.0" encoding="UTF-8"?>` + "\n" +
		`<!DOCTYPE svg PUBLIC "-//W3C//DTD SVG 1.1//EN" "http://www.w3.org/Graphics/SVG/1.1/DTD/svg11.dtd">` + "\n" +
		`<svg ` + svgNamespace + ` viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>` + "\n```\n"
	extracted, ok := extractPelicanSVG(gpt)
	require.True(t, ok)
	assert.Equal(t, `<svg `+svgNamespace+` viewBox="0 0 10 10"><circle cx="5" cy="5" r="4"/></svg>`, extracted)
	assertPelicanSVGWellFormed(t, extracted)

	// Two drawings in one answer: only the first root element is taken.
	two := `<svg ` + svgNamespace + ` viewBox="0 0 10 10"><g id="first"/></svg>` +
		`<svg ` + svgNamespace + ` viewBox="0 0 10 10"><g id="second"/></svg>`
	extracted, ok = extractPelicanSVG(two)
	require.True(t, ok)
	assert.Contains(t, extracted, `id="first"`)
	assert.NotContains(t, extracted, `id="second"`)
	assertPelicanSVGWellFormed(t, extracted)

	// A long answer cut off mid-element keeps what was drawn.
	truncated := `<svg ` + svgNamespace + ` viewBox="0 0 10 10"><g id="rig"><circle cx="5" cy="5" r="4"`
	extracted, ok = extractPelicanSVG(truncated)
	require.True(t, ok)
	assert.Contains(t, extracted, `id="rig"`)
	assert.True(t, strings.HasSuffix(extracted, "</g></svg>"), extracted)
	assertPelicanSVGWellFormed(t, extracted)

	// A look-alike tag must not be mistaken for the drawing.
	_, ok = extractPelicanSVG(`<svgfoo/><svgbar/>`)
	assert.False(t, ok)
}

// Every channel gets all known spellings of the "answer without thinking"
// switch, and the plain variant used for the fallback retry must not carry any
// of them.
func TestPelicanChatRequestThinkingHints(t *testing.T) {
	withHints := newPelicanChatRequest("deepseek-v4.1-flash", true)
	assert.Equal(t, "none", withHints.ReasoningEffort)
	assert.NotNil(t, withHints.THINKING)
	assert.NotNil(t, withHints.ChatTemplateKwargs)
	assert.NotNil(t, withHints.EnableThinking)
	assert.JSONEq(t, `{"type":"disabled"}`, string(withHints.THINKING))
	assert.JSONEq(t, `{"enable_thinking":false}`, string(withHints.ChatTemplateKwargs))
	assert.Equal(t, "false", string(withHints.EnableThinking))

	plain := newPelicanChatRequest("deepseek-v4.1-flash", false)
	assert.Empty(t, plain.ReasoningEffort)
	assert.Nil(t, plain.THINKING)
	assert.Nil(t, plain.ChatTemplateKwargs)
	assert.Nil(t, plain.EnableThinking)
	encoded, err := common.Marshal(plain)
	require.NoError(t, err)
	assert.NotContains(t, string(encoded), "thinking")
	assert.NotContains(t, string(encoded), "reasoning_effort")
	assert.NotContains(t, string(encoded), "chat_template_kwargs")
}

// A strict upstream rejects one unknown argument at a time and names it in the
// error body. Only that switch may be dropped, and enable_thinking must not be
// mistaken for the plain thinking switch.
func TestClearPelicanThinkingHint(t *testing.T) {
	request := newPelicanChatRequest("deepseek-v4.1-flash", true)

	hint := clearPelicanThinkingHint(request, `{"error":{"message":"Unknown parameter: chat_template_kwargs"}}`)
	assert.Equal(t, "chat_template_kwargs", hint)
	assert.Nil(t, request.ChatTemplateKwargs)
	assert.NotNil(t, request.EnableThinking)
	assert.Equal(t, "none", request.ReasoningEffort)

	hint = clearPelicanThinkingHint(request, `unsupported field "enable_thinking"`)
	assert.Equal(t, "enable_thinking", hint)
	assert.Nil(t, request.EnableThinking)
	assert.NotNil(t, request.THINKING, "enable_thinking must not clear the plain thinking switch")

	hint = clearPelicanThinkingHint(request, `unsupported parameter: thinking`)
	assert.Equal(t, "thinking", hint)
	assert.Nil(t, request.THINKING)

	hint = clearPelicanThinkingHint(request, `{"error":{"message":"model not found"}}`)
	assert.Empty(t, hint, "an unrelated rejection leaves every switch untouched")
	plain := newPelicanChatRequest("deepseek-v4.1-flash", false)
	assert.Empty(t, clearPelicanThinkingHint(plain, `unknown field "thinking"`))
}

// The artwork wall reads the running mark from the same lock the scheduler and
// the manual trigger use, so a held group must be visible until it is released.
func TestPelicanGroupRunningFlag(t *testing.T) {
	const group = "pelican-test-group"

	assert.False(t, pelicanGroupRunning(group))
	require.True(t, acquirePelicanGroup(group))
	assert.True(t, pelicanGroupRunning(group))
	assert.False(t, acquirePelicanGroup(group), "a second run must not start while the group is held")

	releasePelicanGroup(group)
	assert.False(t, pelicanGroupRunning(group))
	assert.True(t, acquirePelicanGroup(group), "the group is free again after release")
	releasePelicanGroup(group)
}
