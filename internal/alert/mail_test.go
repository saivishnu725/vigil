package alert

import (
	"strings"
	"testing"
)

func TestBuildEmail(t *testing.T) {
	got := string(buildEmail("vigil@example.com", "me@example.com", "DOWN: site\r\nBcc: evil@example.com", "line 1\nline 2"))

	if !strings.Contains(got, "To: me@example.com\r\n") {
		t.Errorf("missing To header:\n%s", got)
	}
	if strings.Contains(got, "\r\nBcc:") {
		t.Errorf("a header was injected through the subject:\n%s", got)
	}
	if !strings.HasSuffix(got, "\r\n\r\nline 1\r\nline 2\r\n") {
		t.Errorf("body not at the end with CRLF line breaks:\n%q", got)
	}
}
