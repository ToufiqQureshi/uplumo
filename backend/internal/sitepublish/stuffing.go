package sitepublish

import (
	"regexp"
	"slices"
	"strings"

	"github.com/toufiqqureshi/uplumo/backend/internal/contenteditor"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
)

// These mirror the editor's stuffing rule (scoring-caps.ts and SCORING_RULES.caps
// in frontend/src/client/features/content-editor), so the server refuses
// exactly what the editor's "Publish now" button refuses. Both are tested
// with testdata/stuffing.json. Change both together.

// primaryTopic is the first of the draft's comma-separated topics, the one
// the editor scores.
func primaryTopic(topics string) string {
	for topic := range strings.FieldsFuncSeq(topics, func(r rune) bool { return r == ',' || r == '\n' }) {
		if topic = strings.TrimSpace(topic); topic != "" {
			return topic
		}
	}
	return ""
}

// keywordStuffed reports whether the article's visible text repeats topic so
// often that it reads as keyword stuffing: at least 8 uses, more than twice a
// natural 2% of the words, and over 4% of all words.
func keywordStuffed(topic, body string) bool {
	visible := visibleText(body)
	uses := phraseCount(contenteditor.Tokens(visible), contenteditor.Tokens(topic))
	words := contenteditor.CountWords(visible)
	natural := (words*2 + 99) / 100 // ceil(2% of words)
	return uses >= 8 && uses > natural*2 && float64(uses) > 0.04*float64(words)
}

// phraseCount counts separate uses of phrase in tokens.
func phraseCount(tokens, phrase []string) int {
	if len(phrase) == 0 {
		return 0
	}
	uses := 0
	for i := 0; i+len(phrase) <= len(tokens); {
		if slices.Equal(tokens[i:i+len(phrase)], phrase) {
			uses++
			i += len(phrase)
		} else {
			i++
		}
	}
	return uses
}

// bareAddress is a link that shows its own address instead of words.
var bareAddress = regexp.MustCompile(`(?i)^(?:https?://|www\.)\S+$`)

// visibleText is the text a reader sees, one line per block. Code blocks,
// link targets, bare addresses, images and raw HTML are not phrase text.
func visibleText(body string) string {
	source := []byte(body)
	var out strings.Builder
	_ = ast.Walk(markdown.Parser().Parse(text.NewReader(source)), func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			if node.Type() == ast.TypeBlock || node.Kind().String() == "TableCell" {
				out.WriteByte('\n')
			}
			return ast.WalkContinue, nil
		}
		switch n := node.(type) {
		case *ast.Image, *ast.AutoLink, *ast.RawHTML, *ast.HTMLBlock, *ast.CodeBlock, *ast.FencedCodeBlock:
			return ast.WalkSkipChildren, nil
		case *ast.Link:
			if bareAddress.MatchString(nodeText(source, n)) {
				return ast.WalkSkipChildren, nil
			}
		case *ast.Text:
			out.Write(n.Value(source))
			if n.SoftLineBreak() || n.HardLineBreak() {
				out.WriteByte(' ')
			}
		}
		return ast.WalkContinue, nil
	})
	return out.String()
}
