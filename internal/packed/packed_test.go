package packed_test

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/tuannm99/podzone/internal/packed"
)

func TestChoose(t *testing.T) {
	require.Nil(t, packed.JSON([]byte(`{}`)))
	plain := []byte(`"` + strings.Repeat("shirt ", 500) + `"`)
	small := packed.JSON(plain)
	require.Less(t, len(small), len(plain)/10)

	for accept, gets := range map[string]bool{
		"": false, "gzip, deflate, br, zstd": true, "br;q=1, gzip;q=0.8": true, "*": true, "zstd": false,
		"gzip;q=0": false, "gzip; q=0.000": false, "identity": false,
	} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Accept-Encoding", accept)
		header := http.Header{}
		body := packed.Choose(header, r, plain, small)
		require.Equal(t, "Accept-Encoding", header.Get("Vary"), "a cache on the way keeps both")
		if !gets {
			require.Empty(t, header.Get("Content-Encoding"), accept)
			require.Equal(t, plain, body, accept)
			continue
		}
		require.Equal(t, "gzip", header.Get("Content-Encoding"), accept)
		reader, err := gzip.NewReader(strings.NewReader(string(body)))
		require.NoError(t, err)
		back, err := io.ReadAll(reader)
		require.NoError(t, err)
		require.Equal(t, plain, back)
	}

	header := http.Header{}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("Accept-Encoding", "gzip")
	require.Equal(t, plain, packed.Choose(header, r, plain, nil))
	require.Empty(t, header)
}
