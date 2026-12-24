package client

import (
	"strings"
	"testing"

	"github.com/kalfian/cinderseal/internal/mcpserver/servertest"
)

func TestOneLink(t *testing.T) {
	srv := servertest.Start(t, nil)
	c := newClient(t, srv.URL, WithToken(srv.Token("seals:write", "seals:open")))
	for _, password := range []string{"", "with . # % / ? and ü"} {
		made, err := c.Create(t.Context(), Content{Text: "x"}, CreateOptions{MaxViews: 1, Password: password})
		if err != nil {
			t.Fatal(err)
		}
		link, got := SplitLink(" " + made.OneLink() + "\n")
		if link != made.Link || got != made.Password || strings.Contains(made.OneLink(), "?") {
			t.Errorf("%q %q", link, got)
		}
		if content, err := c.Open(t.Context(), link, got); err != nil || content.Text != "x" {
			t.Error(content.Text, err)
		}
	}
	for _, views := range []int{0, 2} {
		made, err := c.Create(t.Context(), Content{Text: "x"}, CreateOptions{MaxViews: views})
		if err != nil {
			t.Fatal(err)
		}
		if made.OneLink() != "" {
			t.Errorf("one link for %d views", views)
		}
		if link, password := SplitLink(made.Link); link != made.Link || password != "" {
			t.Error(link, password)
		}
	}
}
