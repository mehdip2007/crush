package chat

import (
	"strings"
	"testing"

	"github.com/charmbracelet/crush/internal/ui/common"
	"github.com/charmbracelet/crush/internal/ui/rtl"
	"github.com/charmbracelet/crush/internal/ui/styles"
	"github.com/stretchr/testify/require"
)

// TestStreamingRTLMatchesFullRender checks that a right-to-left document
// rendered piece by piece comes out as it does rendered whole. It is not
// parallel: ordering right-to-left text is a process-wide setting.
func TestStreamingRTLMatchesFullRender(t *testing.T) {
	rtl.SetEnabled(true)
	t.Cleanup(func() { rtl.SetEnabled(false) })

	sty := styles.CharmtonePantera()
	renderer := common.MarkdownRenderer(&sty, 61)
	doc := "## عنوان\n\n" +
		strings.Repeat("من از Go استفاده می\u200cکنم و این متن باید شکسته شود.\n\n- فایل `main.go` را باز کنید\n\n", 20) +
		"```go\n" + strings.Repeat("fmt.Println(\"سلام دنیا\")\n", 200)

	var sm streamingMarkdown
	for _, content := range progressivePrefixes(doc, 15) {
		var whole streamingMarkdown
		want := whole.Render(content, 61, renderer)
		require.Equal(t, cells(want), cells(sm.Render(content, 61, renderer)), "at %d bytes", len(content))
	}
}
