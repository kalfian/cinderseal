package client

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	padBlock         = 1024
	maxFiles         = 10
	maxNameLength    = 255 // UTF-16 code units
	maxManifestBytes = 65536

	// maxContentBytes is the highest limit a server can be set to. Most allow
	// less; see Limits.
	maxContentBytes = 100 << 20
	maxBlobBytes    = maxContentBytes + 65536
)

// Content is what a seal protects.
type Content struct {
	Text  string
	Files []File
}

// File is a file in a seal.
type File struct {
	// Name of an opened file is chosen by the sender. It has no path separators
	// and no control characters, but can still be misleading.
	Name string
	// Type is the media type to declare when creating a seal. It is always
	// empty in opened seals, because the sender's claim cannot be trusted.
	Type string
	Data []byte
}

type manifestFile struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Size int    `json:"size"`
}

type manifest struct {
	V          int            `json:"v"`
	TextLength int            `json:"textLength"`
	Files      []manifestFile `json:"files"`
}

func utf16Length(s string) (n int) {
	for _, r := range s {
		n += utf16.RuneLen(r)
	}
	return n
}

func checkContent(c Content) error {
	if len(c.Files) > maxFiles {
		return invalidContent("a seal holds at most 10 files")
	}
	if !utf8.ValidString(c.Text) {
		return invalidContent("the text is not valid UTF-8")
	}
	total := len(c.Text)
	for _, f := range c.Files {
		if !utf8.ValidString(f.Name) || !utf8.ValidString(f.Type) {
			return invalidContent("a file name or type is not valid UTF-8")
		}
		if utf16Length(f.Name) > maxNameLength {
			return invalidContent("a file name is longer than 255 characters")
		}
		total += len(f.Data)
	}
	if total > maxContentBytes {
		return invalidContent("a seal holds at most 100 MiB")
	}
	return nil
}

func paddedLength(n int) int { return (n + padBlock - 1) / padBlock * padBlock }

// encodePayload leaves head bytes free in front of the padded plaintext and
// tail bytes of capacity behind it, so it can be encrypted in place.
func encodePayload(c Content, head, tail int) ([]byte, error) {
	if err := checkContent(c); err != nil {
		return nil, err
	}
	m := manifest{V: 1, TextLength: len(c.Text), Files: []manifestFile{}}
	size := 4 + len(c.Text)
	for _, f := range c.Files {
		m.Files = append(m.Files, manifestFile{f.Name, f.Type, len(f.Data)})
		size += len(f.Data)
	}
	var js bytes.Buffer
	enc := json.NewEncoder(&js)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(m); err != nil {
		return nil, err
	}
	raw := bytes.TrimSuffix(js.Bytes(), []byte("\n"))
	if len(raw) > maxManifestBytes {
		return nil, invalidContent("the file names and types are too long")
	}
	size = paddedLength(size + len(raw))

	out := make([]byte, head+size, head+size+tail)
	rest := out[head:]
	binary.BigEndian.PutUint32(rest, uint32(len(raw)))
	rest = rest[4:]
	rest = rest[copy(rest, raw):]
	rest = rest[copy(rest, c.Text):]
	for _, f := range c.Files {
		rest = rest[copy(rest, f.Data):]
	}
	return out, nil
}

// object returns v as a JSON object with exactly the given keys. encoding/json
// would match struct fields without regard to case.
func object(v any, keys ...string) (map[string]any, bool) {
	m, ok := v.(map[string]any)
	if !ok || len(m) != len(keys) {
		return nil, false
	}
	for _, k := range keys {
		if _, ok := m[k]; !ok {
			return nil, false
		}
	}
	return m, true
}

func jsonSize(v any) (int, bool) {
	const maxSafeInteger = 1<<53 - 1
	f, ok := v.(float64)
	if !ok || f < 0 || f > maxSafeInteger || f != math.Trunc(f) {
		return 0, false
	}
	return int(min(f, math.MaxInt32)), true // the cap is above any payload and safe on 32-bit systems
}

func parseManifest(raw []byte) (m manifest, ok bool) {
	var v any
	if !utf8.Valid(raw) || json.Unmarshal(raw, &v) != nil {
		return m, false
	}
	top, ok := object(v, "v", "textLength", "files")
	if !ok || top["v"] != 1.0 {
		return m, false
	}
	if m.TextLength, ok = jsonSize(top["textLength"]); !ok {
		return m, false
	}
	files, ok := top["files"].([]any)
	if !ok || len(files) > maxFiles {
		return m, false
	}
	for _, v := range files {
		o, ok := object(v, "name", "type", "size")
		if !ok {
			return m, false
		}
		name, isName := o["name"].(string)
		_, isType := o["type"].(string)
		size, isSize := jsonSize(o["size"])
		if !isName || !isType || !isSize || utf16Length(name) > maxNameLength {
			return m, false
		}
		m.Files = append(m.Files, manifestFile{Name: name, Size: size})
	}
	return m, true
}

// decodePayload parses decrypted data. It is untrusted: whoever created the
// seal controls every byte.
func decodePayload(plaintext []byte) (Content, error) {
	total := len(plaintext)
	if total == 0 || total%padBlock != 0 {
		return Content{}, invalidContent("bad length")
	}
	rest := plaintext
	take := func(n int) ([]byte, bool) {
		if n > len(rest) {
			return nil, false
		}
		part := rest[:n:n]
		rest = rest[n:]
		return part, true
	}

	header, _ := take(4)
	n := binary.BigEndian.Uint32(header)
	if n > maxManifestBytes {
		return Content{}, invalidContent("manifest too large")
	}
	raw, ok := take(int(n))
	if !ok {
		return Content{}, invalidContent("a length exceeds the payload")
	}
	m, ok := parseManifest(raw)
	if !ok {
		return Content{}, invalidContent("malformed manifest")
	}
	text, ok := take(m.TextLength)
	if !ok {
		return Content{}, invalidContent("a length exceeds the payload")
	}
	if !utf8.Valid(text) {
		return Content{}, invalidContent("the text is not valid UTF-8")
	}
	c := Content{Text: string(text)}
	for _, f := range m.Files {
		data, ok := take(f.Size)
		if !ok {
			return Content{}, invalidContent("a length exceeds the payload")
		}
		c.Files = append(c.Files, File{Name: sanitizeName(f.Name), Data: data})
	}
	if len(rest) >= padBlock {
		return Content{}, invalidContent("bad padding length")
	}
	for _, b := range rest {
		if b != 0 {
			return Content{}, invalidContent("bad padding")
		}
	}
	return c, nil
}

// sanitizeName gives the same names as the web app: no path separators, no
// control, line-break or bidirectional characters, and never empty, "." or "..".
func sanitizeName(name string) string {
	name = strings.Map(func(r rune) rune {
		switch {
		case unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control):
			return -1
		case r == '/' || r == '\\':
			return '_'
		}
		return r
	}, name)
	name = strings.TrimFunc(name, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
	if name == "" || name == "." || name == ".." {
		return "file"
	}
	return name
}
