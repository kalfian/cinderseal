package client

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func unhex(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestKnownAnswers(t *testing.T) {
	linkKey, ok1 := decode(vectorLinkKey, keyBytes)
	salt, ok2 := decode(vectorSalt, saltBytes)
	blob, err := base64.StdEncoding.DecodeString(vectorBlob)
	if !ok1 || !ok2 || err != nil {
		t.Fatal("bad vectors")
	}
	nfc, err := normalizePassword(vectorPassword)
	if err != nil {
		t.Fatal(err)
	}
	openToken, encKey, err := sealKeys(linkKey, vectorPassword, salt)
	if err != nil {
		t.Fatal(err)
	}
	proof := linkProof(linkKey)
	for name, pair := range map[string][2]string{
		"pwKey":         {hex.EncodeToString(passwordKey(nfc, salt)), vectorPwKey},
		"linkProof":     {encode(proof), vectorLinkProof},
		"linkProofHash": {encode(hash(proof)), vectorLinkProofHash},
		"openToken":     {encode(openToken), vectorOpenToken},
		"openTokenHash": {encode(hash(openToken)), vectorOpenTokenHash},
		"encKey":        {hex.EncodeToString(encKey), vectorEncKey},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s = %s, want %s", name, pair[0], pair[1])
		}
	}

	content := Content{Text: vectorText, Files: []File{{Name: vectorFileName, Type: vectorFileType, Data: []byte(vectorFileData)}}}
	made, err := encrypt(content, encKey, salt, unhex(t, vectorIV))
	if err != nil || !bytes.Equal(made, blob) {
		t.Errorf("encrypt gives another blob, err %v", err)
	}

	open := func(blob, key, salt []byte) (Content, error) { return decrypt(slices.Clone(blob), key, salt) }
	got, err := open(blob, encKey, salt)
	if err != nil || got.Text != vectorText || len(got.Files) != 1 || got.Files[0].Name != vectorFileName ||
		got.Files[0].Type != "" || string(got.Files[0].Data) != vectorFileData {
		t.Errorf("decrypt: %+v, %v", got, err)
	}

	flip := func(b []byte, i int) []byte { b = slices.Clone(b); b[i] ^= 1; return b }
	for name, try := range map[string][3][]byte{
		"iv":         {flip(blob, 0), encKey, salt},
		"ciphertext": {flip(blob, 100), encKey, salt},
		"tag":        {flip(blob, len(blob)-1), encKey, salt},
		"key":        {blob, flip(encKey, 0), salt},
		"salt":       {blob, encKey, flip(salt, 0)},
		"truncated":  {blob[:len(blob)-1], encKey, salt},
		"short":      {blob[:ivBytes+tagBytes-1], encKey, salt},
		"empty":      {nil, encKey, salt},
	} {
		if c, err := open(try[0], try[1], try[2]); !errors.Is(err, ErrDecryptFailed) || c.Text != "" {
			t.Errorf("changed %s: %v", name, err)
		}
	}
}

func TestDecodeIsCanonical(t *testing.T) {
	v := vectorLinkKey
	for _, s := range []string{"", v[1:], v + "A", v + "=", v[:42] + "9", "+" + v[1:], " " + v[1:], v[:10] + "\n" + v[10:]} {
		if _, ok := decode(s, keyBytes); ok {
			t.Errorf("accepted %q", s)
		}
	}
}

func TestPasswords(t *testing.T) {
	marks := func(n int) string { return "password" + strings.Repeat("\u0323", n) }
	for _, p := range []string{"", "1234567", strings.Repeat("\U0001f511", 7), strings.Repeat("e\u0301", 7), "12345678\xff", marks(31)} {
		if err := checkNewPassword(p); !errors.Is(err, ErrInvalidPassword) {
			t.Errorf("%q: %v", p, err)
		}
	}
	for _, p := range []string{"12345678", strings.Repeat("\U0001f511", 8), marks(30), "a\u034fbcdefgh"} {
		if err := checkNewPassword(p); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
}

func TestGeneratePassword(t *testing.T) {
	pattern := regexp.MustCompile(`^([a-hj-km-np-z2-9]{4}-){5}[a-hj-km-np-z2-9]{4}$`)
	count := map[rune]int{}
	for range 5000 {
		p := GeneratePassword()
		if !pattern.MatchString(p) {
			t.Fatalf("bad format: %q", p)
		}
		for _, r := range p {
			count[r]++
		}
	}
	// 120000 characters: 3871 of each on average, with a deviation of 61.
	for _, r := range passwordAlphabet {
		if n := count[r]; n < 3400 || n > 4350 {
			t.Errorf("%c appears %d times", r, n)
		}
	}
}

func roundTrip(c Content) (Content, error) {
	raw, err := encodePayload(c, 0, 0)
	if err != nil {
		return Content{}, err
	}
	return decodePayload(raw)
}

func TestPayloadRoundTrip(t *testing.T) {
	var ten []File
	for i := range 10 {
		ten = append(ten, File{Name: "f" + string(rune('0'+i)), Data: []byte{byte(i)}})
	}
	for name, c := range map[string]Content{
		"nothing":        {},
		"text":           {Text: "h\u00e9llo \U0001f511\x00 <&> \u2028"},
		"BOM":            {Text: "\ufeffx"},
		"files":          {Text: "x", Files: []File{{Name: "empty"}, {Name: "b <&>.txt", Data: []byte{0, 0}}}},
		"ten files":      {Files: ten},
		"longest name":   {Files: []File{{Name: strings.Repeat("\U0001f511", 127) + "n"}}},
		"several blocks": {Files: []File{{Name: "big", Data: bytes.Repeat([]byte("abc"), 100_000)}}},
	} {
		got, err := roundTrip(c)
		if err != nil || got.Text != c.Text || len(got.Files) != len(c.Files) {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for i, f := range got.Files {
			if f.Name != c.Files[i].Name || !bytes.Equal(f.Data, c.Files[i].Data) {
				t.Errorf("%s: file %d differs", name, i)
			}
		}
	}
	for name, c := range map[string]Content{
		"11 files":     {Files: append(ten, File{})},
		"long name":    {Files: []File{{Name: strings.Repeat("\U0001f511", 128)}}},
		"invalid text": {Text: "\xff"},
		"invalid name": {Files: []File{{Name: "\xff"}}},
		"huge type":    {Files: []File{{Type: strings.Repeat("x", maxManifestBytes)}}},
		"too large":    {Files: []File{{Data: make([]byte, maxContentBytes+1)}}},
	} {
		if _, err := roundTrip(c); !errors.Is(err, ErrInvalidContent) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for used, want := range map[int]int{1023: 1024, 1024: 1024, 1025: 2048} {
		overhead := 4 + len(`{"v":1,"textLength":900,"files":[]}`)
		raw, err := encodePayload(Content{Text: strings.Repeat("x", used-overhead)}, 0, 0)
		if err != nil || len(raw) != want {
			t.Errorf("%d bytes are padded to %d, %v", used, len(raw), err)
		}
	}
}

func payload(manifest string, body []byte, length int) []byte {
	used := 4 + len(manifest) + len(body)
	if length == 0 {
		length = paddedLength(used)
	}
	out := make([]byte, length)
	binary.BigEndian.PutUint32(out, uint32(len(manifest)))
	copy(out[4:], manifest)
	copy(out[4+len(manifest):], body)
	return out
}

func TestUntrustedPayload(t *testing.T) {
	file := `{"name":"a","type":"","size":0}`
	accept := []string{
		`{"v":1,"textLength":1,"files":[` + file + `]}`,
		` {"files":[],"textLength":1e0,"v":1.0} `,                // JSON numbers, as in the browser
		`{"v":2,"v":1,"textLength":9,"textLength":1,"files":[]}`, // the last duplicate wins in both
	}
	for _, m := range accept {
		if c, err := decodePayload(payload(m, []byte("x"), 0)); err != nil || c.Text != "x" {
			t.Errorf("%s: %v", m, err)
		}
	}
	name256, _ := json.Marshal(strings.Repeat("n", 256))
	for _, m := range []string{
		``, `{`, `null`, `[]`, `{}`, "\ufeff" + accept[0], accept[0] + `x`,
		`{"v":2,"textLength":0,"files":[]}`,
		`{"v":"1","textLength":0,"files":[]}`,
		`{"v":1,"files":[]}`,
		`{"v":1,"textLength":0,"files":[],"extra":1}`,
		`{"V":1,"textLength":0,"files":[]}`,
		`{"v":1,"textlength":0,"files":[]}`,
		`{"v":1,"textLength":-1,"files":[]}`,
		`{"v":1,"textLength":0.5,"files":[]}`,
		`{"v":1,"textLength":"0","files":[]}`,
		`{"v":1,"textLength":null,"files":[]}`,
		`{"v":1,"textLength":9007199254740992,"files":[]}`,
		`{"v":1,"textLength":9007199254740991,"files":[]}`,
		`{"v":1,"textLength":1e999,"files":[]}`,
		`{"v":1,"textLength":5000,"files":[]}`,
		`{"v":1,"textLength":0,"files":{}}`,
		`{"v":1,"textLength":0,"files":null}`,
		`{"v":1,"textLength":0,"files":[null]}`,
		`{"v":1,"textLength":0,"files":[{"name":"a","size":0}]}`,
		`{"v":1,"textLength":0,"files":[{"name":"a","type":"","size":0,"x":0}]}`,
		`{"v":1,"textLength":0,"files":[{"name":1,"type":"","size":0}]}`,
		`{"v":1,"textLength":0,"files":[{"name":"a","type":1,"size":0}]}`,
		`{"v":1,"textLength":0,"files":[{"name":` + string(name256) + `,"type":"","size":0}]}`,
		`{"v":1,"textLength":0,"files":[{"name":"a","type":"","size":-1}]}`,
		`{"v":1,"textLength":0,"files":[{"name":"a","type":"","size":5000}]}`,
		`{"v":1,"textLength":600,"files":[{"name":"a","type":"","size":600}]}`,
		`{"v":1,"textLength":0,"files":[` + strings.Repeat(file+",", 10) + file + `]}`,
		"\"\xff\"",
	} {
		if _, err := decodePayload(payload(m, nil, 0)); !errors.Is(err, ErrInvalidContent) {
			t.Errorf("%q: %v", m, err)
		}
	}

	empty := `{"v":1,"textLength":0,"files":[]}`
	bad := map[string][]byte{
		"empty":        nil,
		"length":       payload(empty, nil, 1000),
		"padding size": payload(empty, nil, 2048),
		"text":         payload(`{"v":1,"textLength":1,"files":[]}`, []byte{0xff}, 0),
		"padding":      payload(empty, []byte{1}, 0),
		"last byte":    payload(empty, nil, 0),
	}
	bad["last byte"][1023] = 1
	for _, n := range []uint32{1021, 0xffffffff} {
		p := payload(empty, nil, 0)
		binary.BigEndian.PutUint32(p, n)
		bad["manifest length "+string(rune('0'+n%10))] = p
	}
	for name, p := range bad {
		if _, err := decodePayload(p); !errors.Is(err, ErrInvalidContent) {
			t.Errorf("bad %s: %v", name, err)
		}
	}
	c, err := decodePayload(payload(`{"v":1,"textLength":0,"files":[{"name":"../a\u202efdp.exe","type":"","size":0}]}`, nil, 0))
	if err != nil || c.Files[0].Name != ".._afdp.exe" {
		t.Errorf("%+v, %v", c, err)
	}
}

func TestSanitizeName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf": "report.pdf", ".env": ".env",
		"../../etc/passwd": ".._.._etc_passwd", `C:\x\y.txt`: "C:_x_y.txt",
		"a\x00\n\r\t\x7f\u0085\u2028\u2029b":                                        "ab",
		"\u202a\u202b\u202c\u202d\u202e\u2066\u2067\u2068\u2069\u200e\u200f\u061cx": "x",
		"\ufeff x\u00a0": "x", "": "file", "   ": "file", ".": "file", "..": "file", " .\u202e. ": "file",
	} {
		if got := sanitizeName(in); got != want {
			t.Errorf("%q becomes %q, want %q", in, got, want)
		}
	}
}
