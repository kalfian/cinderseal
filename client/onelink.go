package client

import (
	"net/url"
	"strings"
)

// OneLink returns a link that also holds the password, so that it opens the
// seal alone. It is only for seals that burn after one view, and "" for others:
// there, a leaked link would keep working. Like the key, the password is in the
// fragment, which browsers do not send to the server.
func (c *Created) OneLink() string {
	if c.Seal.MaxViews == nil || *c.Seal.MaxViews != 1 {
		return ""
	}
	return c.Link + "." + url.PathEscape(c.Password)
}

// OneLink reports whether the seal may be opened with the password from its
// link. That is only meant for the one view of a seal.
func (i *Info) OneLink() bool { return i.ViewsRemaining != nil && *i.ViewsRemaining == 1 }

// SplitLink separates the password from a link made by OneLink. For other
// links password is "".
func SplitLink(raw string) (link, password string) {
	raw = strings.TrimSpace(raw)
	address, fragment, _ := strings.Cut(raw, "#")
	key, escaped, found := strings.Cut(fragment, ".")
	if !found {
		return raw, ""
	}
	password, err := url.PathUnescape(escaped)
	if err != nil {
		return raw, "" // refused later as an invalid link
	}
	return address + "#" + key, password
}
