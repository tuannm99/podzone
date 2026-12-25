// Package packed compresses an answer once for all who get it. The entrance passes on what is compressed already;
// otherwise it does so for each buyer, which was most of its work.
package packed

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"strings"
)

// small is where Caddy starts to compress.
const small = 512

// JSON is body for browsers that take gzip, or nil when it is not worth it.
func JSON(body []byte) []byte {
	if len(body) < small {
		return nil
	}
	var out bytes.Buffer
	w := gzip.NewWriter(&out)
	// A buffer takes everything.
	_, _ = w.Write(body)
	_ = w.Close()
	return out.Bytes()
}

// Choose has what goes out to the one who asks, and sets the headers that say so.
func Choose(header http.Header, r *http.Request, plain, packed []byte) []byte {
	if packed == nil {
		return plain
	}
	header.Add("Vary", "Accept-Encoding")
	if !Accepts(r) {
		return plain
	}
	header.Set("Content-Encoding", "gzip")
	return packed
}

// Accepts tells whether the caller takes gzip.
func Accepts(r *http.Request) bool {
	for one := range strings.SplitSeq(strings.Join(r.Header.Values("Accept-Encoding"), ","), ",") {
		name, quality, _ := strings.Cut(one, ";")
		if name = strings.TrimSpace(name); name != "gzip" && name != "*" {
			continue
		}
		// q=0, also as 0.000, is a no.
		value, found := strings.CutPrefix(strings.ReplaceAll(quality, " ", ""), "q=")
		return !found || strings.Trim(value, "0.") != ""
	}
	return false
}
