// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#13): created. What Media
// and Streaming send, what they answer, and how often they are sent.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// answering makes a client whose server gives status and body to every request
// that is as method, path and sent say, and counts them.
func answering(t *testing.T, method, path string, sent map[string]interface{}, status int, body interface{}) (*Client, *int) {
	t.Helper()
	calls := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*calls++
		if r.Method != method || r.URL.EscapedPath() != path {
			t.Errorf("request = %s %s, want %s %s", r.Method, r.URL.EscapedPath(), method, path)
		}
		if sent != nil {
			if got := decodeJSONBody(t, r); !reflect.DeepEqual(got, sent) {
				t.Errorf("body = %v, want %v", got, sent)
			}
		}
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, Retries: 1}), calls
}

func succeeded(data map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{"success": true, "data": data}
}

func refused(code string, details map[string]interface{}) map[string]interface{} {
	return map[string]interface{}{
		"success": false, "error": map[string]interface{}{"code": code, "message": "x", "details": details},
	}
}

func TestMediaProbe(t *testing.T) {
	const path = "/api/v1/media/probe"
	c, _ := answering(t, "POST", path, map[string]interface{}{"sourceUrl": "https://v.test/a", "mode": "soft"},
		200, succeeded(map[string]interface{}{"ok": true, "container": "mp4"}))
	got, err := c.Media.Probe(MediaProbeRequest{SourceURL: "https://v.test/a", Mode: "soft"})
	if err != nil || !got.OK || got.Container != "mp4" {
		t.Fatalf("Probe = %+v, %v", got, err)
	}

	c, _ = answering(t, "POST", path, map[string]interface{}{"sourceUrl": "https://v.test/a"},
		400, refused("PROBE_FAILED", map[string]interface{}{"reason": "SOURCE_TOO_SMALL"}))
	_, err = c.Media.Probe(MediaProbeRequest{SourceURL: "https://v.test/a"})
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.Code != ErrCodeProbeFailed || apiErr.Details["reason"] != MediaProbeSourceTooSmall {
		t.Errorf("Probe error = %v", err)
	}
}

func TestMediaIngest(t *testing.T) {
	const path = "/api/v1/media/ingest"
	no := false
	req := CreateMediaIngestRequest{Module: "properties", EntityID: "p1", SourceURL: "https://v.test/a"}
	body := map[string]interface{}{"module": "properties", "entityId": "p1", "sourceUrl": "https://v.test/a"}

	c, _ := answering(t, "POST", path, body, 201, succeeded(map[string]interface{}{
		"id": "j1", "status": "completed", "streamingAssetId": "a1", "metadata": map[string]interface{}{"streamingStatus": "pending"},
	}))
	job, err := c.Media.Ingest(req)
	if err != nil || job.ID != "j1" || job.StreamingAssetID == nil || *job.StreamingAssetID != "a1" {
		t.Fatalf("Ingest = %+v, %v", job, err)
	}

	// A source that was refused: a 400 that holds the job.
	req.CallerRef, req.MimeType, req.SubmitStreaming = "r1", "video/mp4", &no
	body["callerRef"], body["mimeType"], body["submitStreaming"] = "r1", "video/mp4", false
	c, _ = answering(t, "POST", path, body, 400, succeeded(map[string]interface{}{
		"id": "j2", "status": "probe_failed", "metadata": map[string]interface{}{"code": "SOURCE_NOT_VIDEO"},
	}))
	job, err = c.Media.Ingest(req)
	if err != nil || job.Status != "probe_failed" || job.Metadata["code"] != MediaProbeSourceNotVideo {
		t.Fatalf("Ingest of a refused source = %+v, %v", job, err)
	}

	// Any other 400 is an error.
	c, _ = answering(t, "POST", path, nil, 400, refused("BAD_REQUEST", nil))
	var apiErr *APIError
	if _, err = c.Media.Ingest(req); !errors.As(err, &apiErr) || apiErr.Code != "BAD_REQUEST" {
		t.Errorf("Ingest error = %v", err)
	}
}

func TestStreaming(t *testing.T) {
	c, _ := answering(t, "POST", "/api/v1/streaming/video/submit", map[string]interface{}{
		"module": "properties", "entityId": "p1", "sourceUrl": "https://v.test/a", "callerRef": "r1",
	}, 201, succeeded(map[string]interface{}{"id": "a1", "status": "pending"}))
	asset, err := c.Streaming.Submit(SubmitStreamingVideoRequest{
		Module: "properties", EntityID: "p1", SourceURL: "https://v.test/a", CallerRef: "r1",
	})
	if err != nil || asset.ID != "a1" || asset.Status != "pending" || asset.PlaybackURLs != nil {
		t.Fatalf("Submit = %+v, %v", asset, err)
	}

	c, _ = answering(t, "GET", "/api/v1/streaming/video/assets/a%2Fb", nil, 200, succeeded(map[string]interface{}{
		"id": "a/b", "status": "ready", "durationSeconds": 12.5, "playbackUrls": map[string]interface{}{"hls": "https://p.test/x.m3u8"},
	}))
	asset, err = c.Streaming.GetAsset("a/b")
	if err != nil || asset.PlaybackURLs == nil || asset.PlaybackURLs.HLS != "https://p.test/x.m3u8" || *asset.DurationSeconds != 12.5 {
		t.Fatalf("GetAsset = %+v, %v", asset, err)
	}

	c, _ = answering(t, "GET", "/api/v1/media/ingest/a%2Fb", nil, 200, succeeded(map[string]interface{}{"id": "a/b"}))
	if job, err := c.Media.GetIngest("a/b"); err != nil || job.ID != "a/b" {
		t.Fatalf("GetIngest = %+v, %v", job, err)
	}
}

func TestVideoCallsThatMakeSomethingAreSentOnce(t *testing.T) {
	calls := []struct {
		path string
		want int
		call func(c *Client) error
	}{
		{"/api/v1/media/probe", 2, func(c *Client) error {
			_, err := c.Media.Probe(MediaProbeRequest{})
			return err
		}},
		{"/api/v1/media/ingest", 1, func(c *Client) error {
			_, err := c.Media.Ingest(CreateMediaIngestRequest{})
			return err
		}},
		{"/api/v1/streaming/video/submit", 1, func(c *Client) error {
			_, err := c.Streaming.Submit(SubmitStreamingVideoRequest{})
			return err
		}},
	}
	for _, tc := range calls {
		path, call := tc.path, tc.call
		t.Run(path, func(t *testing.T) {
			c, sent := answering(t, "POST", path, nil, 503, refused("X", nil))
			if err := call(c); err == nil || *sent != tc.want {
				t.Errorf("after a 503: %d calls, want %d, error %v", *sent, tc.want, err)
			}

			gone := httptest.NewServer(http.NotFoundHandler())
			gone.Close()
			if err := call(NewClient(ClientConfig{APIKey: "test", BaseURL: gone.URL, FailOpen: true})); err == nil {
				t.Error("no answer is not an error with FailOpen")
			}
		})
	}
}
