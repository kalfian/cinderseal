package client

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

// The values of docs/CRYPTO.md, version 1.
const (
	cryptoVersion = 1
	keyBytes      = 32
	saltBytes     = 16
	ivBytes       = 12
	tagBytes      = 16

	minPasswordLength = 8

	aadPrefix = "cinderseal/v1"
	infoLink  = "cinderseal/v1/link"
	infoEnc   = "cinderseal/v1/enc"
	infoOpen  = "cinderseal/v1/open"
)

func encode(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// decode accepts only the canonical, unpadded base64url form of n bytes.
func decode(s string, n int) ([]byte, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	// The decoder skips line breaks and accepts stray bits at the end.
	return b, err == nil && len(b) == n && encode(b) == s
}

func randomBytes(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // never fails
	return b
}

func hash(b []byte) []byte {
	sum := sha256.Sum256(b)
	return sum[:]
}

func derive(ikm, salt []byte, info string) []byte {
	key, err := hkdf.Key(sha256.New, ikm, salt, info, keyBytes)
	if err != nil {
		panic(err) // only for an impossible length, or a short key in FIPS mode
	}
	return key
}

func linkProof(linkKey []byte) []byte { return derive(linkKey, nil, infoLink) }

// normalizePassword returns the NFC form that all clients derive keys from.
func normalizePassword(password string) (string, error) {
	if password == "" {
		return "", fmt.Errorf("%w: it is empty", ErrInvalidPassword)
	}
	if !utf8.ValidString(password) {
		return "", fmt.Errorf("%w: it is not valid UTF-8", ErrInvalidPassword)
	}
	nfc := norm.NFC.String(password)
	// x/text inserts U+034F into runs of more than 30 combining marks, which
	// browsers do not. Refusing beats deriving a key no other client can.
	const joiner = "\u034f"
	if strings.Count(nfc, joiner) != strings.Count(password, joiner) {
		return "", fmt.Errorf("%w: too many combining characters in a row", ErrInvalidPassword)
	}
	return nfc, nil
}

func checkNewPassword(password string) error {
	nfc, err := normalizePassword(password)
	if err == nil && utf8.RuneCountInString(nfc) < minPasswordLength {
		err = fmt.Errorf("%w: use at least %d characters", ErrInvalidPassword, minPasswordLength)
	}
	return err
}

func passwordKey(nfc string, salt []byte) []byte {
	return argon2.IDKey([]byte(nfc), salt, 3, 64*1024, 1, keyBytes)
}

// sealKeys is slow and takes 64 MiB of memory on purpose.
func sealKeys(linkKey []byte, password string, salt []byte) (openToken, encKey []byte, err error) {
	nfc, err := normalizePassword(password)
	if err != nil {
		return nil, nil, err
	}
	pwKey := passwordKey(nfc, salt)
	ikm := append(append(make([]byte, 0, 2*keyBytes), linkKey...), pwKey...)
	openToken, encKey = derive(ikm, salt, infoOpen), derive(ikm, salt, infoEnc)
	// Best effort: the garbage collector may have left copies.
	clear(ikm)
	clear(pwKey)
	return openToken, encKey, nil
}

func newGCM(encKey []byte) cipher.AEAD {
	block, err := aes.NewCipher(encKey)
	if err != nil {
		panic(err) // the key always has 32 bytes
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		panic(err)
	}
	return gcm
}

func additionalData(salt []byte) []byte { return append([]byte(aadPrefix), salt...) }

// encrypt returns iv || ciphertext || tag.
func encrypt(content Content, encKey, salt, iv []byte) ([]byte, error) {
	blob, err := encodePayload(content, ivBytes, tagBytes)
	if err != nil {
		return nil, err
	}
	copy(blob, iv)
	// In place: seals can be large.
	return newGCM(encKey).Seal(blob[:ivBytes], iv, blob[ivBytes:], additionalData(salt)), nil
}

// decrypt overwrites blob; the result shares its memory.
func decrypt(blob, encKey, salt []byte) (Content, error) {
	if len(blob) < ivBytes+tagBytes {
		return Content{}, ErrDecryptFailed
	}
	ciphertext := blob[ivBytes:]
	plaintext, err := newGCM(encKey).Open(ciphertext[:0], blob[:ivBytes], ciphertext, additionalData(salt))
	if err != nil {
		return Content{}, ErrDecryptFailed
	}
	return decodePayload(plaintext)
}

// passwordAlphabet has no look-alikes: 0/o and 1/l/i are missing.
const passwordAlphabet = "abcdefghjkmnpqrstuvwxyz23456789"

// GeneratePassword returns a random seal password such as
// "k7mp-x2vd-9htq-c4rw-n8ej-b3ys" with about 118 bits of entropy.
func GeneratePassword() string {
	const groups, groupLength = 6, 4
	// Higher bytes are rejected: they would favour the start of the alphabet.
	const limit = 256 - 256%len(passwordAlphabet)
	out := make([]byte, 0, groups*(groupLength+1))
	for {
		for _, b := range randomBytes(32) {
			if int(b) >= limit {
				continue
			}
			out = append(out, passwordAlphabet[int(b)%len(passwordAlphabet)])
			if len(out) == groups*(groupLength+1)-1 {
				return string(out)
			}
			if len(out)%(groupLength+1) == groupLength {
				out = append(out, '-')
			}
		}
	}
}
