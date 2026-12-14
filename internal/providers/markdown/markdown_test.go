package markdown

import (
	"strings"
	"testing"
)

func TestRender(t *testing.T) {
	src := "---\ntags: [a]\n---\n# Hi\n\n- [x] done\n\nSee [[Other Note]]\n\n<script>alert(1)</script><img src=x onerror=alert(1)>"
	out, err := New().Render(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", "onerror", "tags:"} {
		if strings.Contains(out, bad) {
			t.Errorf("output contains %q:\n%s", bad, out)
		}
	}
	for _, want := range []string{"<h1", `type="checkbox"`, "checked", `href="/search?q=Other%20Note"`} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}
