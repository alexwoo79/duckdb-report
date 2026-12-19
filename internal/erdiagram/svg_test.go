package erdiagram

import (
	"strings"
	"testing"
)

func TestSVGRendersCompleteDiagram(t *testing.T) {
	t.Parallel()
	theme, err := ThemeByName("dark")
	if err != nil {
		t.Fatal(err)
	}
	layout := Build(testGraph(), theme)
	content := string(SVG(layout))
	for _, expected := range []string{
		`<svg`,
		`sales ER Diagram`,
		`customers`,
		`orders`,
		`order_details`,
		`customer_id`,
		`order item relation`,
		`er-arrow-load`,
		`er-node-clip-0`,
	} {
		if !strings.Contains(content, expected) {
			t.Fatalf("SVG missing %q\n%s", expected, content)
		}
	}
}
