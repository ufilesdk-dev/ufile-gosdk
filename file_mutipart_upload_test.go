package ufsdk

import (
	"bytes"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestUploadPartReusesHTTPConnection(t *testing.T) {
	body := []byte(`{"PartNumber":0,"pad":"` + strings.Repeat("a", 8192) + `"}`)
	var newConns int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", "\"part-etag\"")
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			atomic.AddInt64(&newConns, 1)
		}
	}
	srv.Start()
	defer srv.Close()

	req, err := NewFileRequest(&Config{
		PublicKey:  "pub",
		PrivateKey: "priv",
		BucketName: "test-bucket",
		Endpoint:   srv.URL,
	}, srv.Client())
	if err != nil {
		t.Fatalf("NewFileRequest failed: %v", err)
	}

	state := &MultipartState{
		UploadID: "upload-1",
		BlkSize:  4,
		Etags:    make(map[int]string),
		keyName:  "demo.bin",
		mimeType: "application/octet-stream",
	}

	for part := 0; part < 3; part++ {
		if err := req.UploadPart(bytes.NewBufferString("abcd"), state, part); err != nil {
			t.Fatalf("UploadPart(%d) failed: %v", part, err)
		}
	}
	if err := req.UploadPartCopy(state, 3, "src-bucket", "src-obj", 0, 4); err != nil {
		t.Fatalf("UploadPartCopy failed: %v", err)
	}

	if got := atomic.LoadInt64(&newConns); got != 1 {
		t.Fatalf("expected HTTP/1.1 connection reuse (1 TCP connection), got %d new connections", got)
	}
}
