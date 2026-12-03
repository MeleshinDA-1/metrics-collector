package middleware

import (
	"bytes"
	"crypto/rsa"
	"io"
	"net/http"

	"github.com/MeleshinDA-1/metrics-collector/internal/metriccrypto"
)

func DecryptMetrics(private *rsa.PrivateKey, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/updates/" {
			next.ServeHTTP(w, r)
			return
		}
		if r.Header.Get("Content-Encoding") != metriccrypto.ContentEncoding {
			http.Error(w, "encrypted metrics required", http.StatusBadRequest)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 8<<20))
		if err != nil {
			http.Error(w, "unable to read encrypted metrics", http.StatusBadRequest)
			return
		}
		body, err = metriccrypto.Decrypt(private, body)
		if err != nil {
			http.Error(w, "unable to decrypt metrics", http.StatusBadRequest)
			return
		}

		r.Body = io.NopCloser(bytes.NewReader(body))
		r.ContentLength = int64(len(body))
		r.Header.Del("Content-Length")
		r.Header.Set("Content-Encoding", "gzip")
		next.ServeHTTP(w, r)
	})
}
