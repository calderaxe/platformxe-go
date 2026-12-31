// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-11-11, pending release):
// - Created (Batch A closing fix, fix5 code review M4, NO-DRIFT): SendEmail
//   sends "from" and a "replyTo" list as given and reads { messageId,
//   provider, queued }.
//
// CHANGELOG (2026-12-20, v1.21.0 pending, platformxe#116/#118):
// - "noQueue" reaches the email send and the template send as a JSON boolean.
//
// CHANGELOG (2026-12-26, v1.26.0 pending, platformxe#58):
// - A stored file attachment is sent as given.
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#58):
// - An email with a stored file waits 65 s and is not sent again after a 503.
// =============================================================================

package platformxe

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMessagingSendEmailFromAndReplyToList(t *testing.T) {
	srv := newTestServer(t, func(r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/messaging/email/send" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		body := decodeJSONBody(t, r)
		if body["from"] != "App <hello@app.ng>" {
			t.Errorf("from not sent: %#v", body["from"])
		}
		reply, ok := body["replyTo"].([]interface{})
		if !ok || len(reply) != 2 || reply[0] != "desk@app.ng" || reply[1] != "Ops <ops@app.ng>" {
			t.Errorf("replyTo list not sent as a list: %#v", body["replyTo"])
		}
	}, map[string]interface{}{"messageId": "m1", "provider": "primary", "queued": false})
	t.Cleanup(srv.Close)
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})

	got, err := c.Messaging.SendEmail(map[string]interface{}{
		"from":    "App <hello@app.ng>",
		"to":      []string{"jane@acme.ng"},
		"subject": "Hi",
		"html":    "<p>Hi</p>",
		"replyTo": []string{"desk@app.ng", "Ops <ops@app.ng>"},
	})
	if err != nil {
		t.Fatalf("SendEmail: %v", err)
	}
	if got.MessageID != "m1" || got.Provider != "primary" || got.Queued {
		t.Errorf("unexpected result: %#v", got)
	}
}

func TestSendEmailStoredFileAttachment(t *testing.T) {
	srv := newTestServer(t, func(r *http.Request) {
		list, ok := decodeJSONBody(t, r)["attachments"].([]interface{})
		if !ok || len(list) != 1 {
			t.Fatalf("attachments not sent as a list: %#v", list)
		}
		entry, _ := list[0].(map[string]interface{})
		if entry["fileId"] != "f_1" || entry["filename"] != "Offer.pdf" || len(entry) != 2 {
			t.Errorf("stored file attachment changed: %#v", entry)
		}
	}, map[string]interface{}{"messageId": "m1", "provider": "primary", "queued": false})
	t.Cleanup(srv.Close)
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})

	if _, err := c.Messaging.SendEmail(map[string]interface{}{
		"from": "hello@app.ng", "to": []string{"jane@acme.ng"}, "subject": "Hi", "html": "<p>Hi</p>",
		"attachments": []map[string]string{{"fileId": "f_1", "filename": "Offer.pdf"}},
	}); err != nil {
		t.Fatalf("SendEmail: %v", err)
	}
}

func TestSendEmailWithAStoredFileIsSentOnce(t *testing.T) {
	type attachment struct {
		FileID   string `json:"fileId,omitempty"`
		Filename string `json:"filename,omitempty"`
	}
	inline := map[string]interface{}{"filename": "a.txt", "content": "YQ=="}
	for name, tc := range map[string]struct {
		attachments interface{}
		want        int
	}{
		"none":          {nil, 2},
		"inline":        {[]map[string]interface{}{inline}, 2},
		"stored":        {[]map[string]string{{"fileId": "f_1"}}, 1},
		"mixed":         {[]interface{}{inline, map[string]interface{}{"fileId": "f_1"}}, 1},
		"a struct":      {[]attachment{{FileID: "f_1"}}, 1},
		"inline struct": {[]attachment{{Filename: "a.txt"}}, 2},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				calls++
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			t.Cleanup(srv.Close)
			c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, Retries: 1})
			if _, err := c.Messaging.SendEmail(map[string]interface{}{"attachments": tc.attachments}); err == nil {
				t.Error("a 503 is not an error")
			}
			if calls != tc.want {
				t.Errorf("sent %d times, want %d", calls, tc.want)
			}
		})
	}
}

func TestSlowCallTimeout(t *testing.T) {
	for seconds, want := range map[int]time.Duration{0: 65 * time.Second, 90: 90 * time.Second} {
		if got := NewClient(ClientConfig{Timeout: seconds}).slowOnceCallOptions().timeout; got != want {
			t.Errorf("client timeout %d s: waits %v, want %v", seconds, got, want)
		}
	}
}

func TestNoQueueIsSentOnEmailAndTemplateSend(t *testing.T) {
	var paths []string
	srv := newTestServer(t, func(r *http.Request) {
		paths = append(paths, r.URL.Path)
		body := decodeJSONBody(t, r)
		if body["noQueue"] != true {
			t.Errorf("%s: noQueue not sent as true: %#v", r.URL.Path, body["noQueue"])
		}
	}, map[string]interface{}{"messageId": "m1", "provider": "primary", "queued": false})
	t.Cleanup(srv.Close)
	c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL})

	if _, err := c.Messaging.SendEmail(map[string]interface{}{
		"from": "hello@app.ng", "to": []string{"jane@acme.ng"}, "subject": "Hi", "html": "<p>Hi</p>", "noQueue": true,
	}); err != nil {
		t.Fatalf("SendEmail: %v", err)
	}
	if _, err := c.Templates.Send("tpl_1", map[string]interface{}{"to": []string{"jane@acme.ng"}, "noQueue": true}); err != nil {
		t.Fatalf("Templates.Send: %v", err)
	}
	if len(paths) != 2 || paths[0] != "/api/v1/messaging/email/send" || paths[1] != "/api/v1/templates/tpl_1/send" {
		t.Errorf("unexpected paths: %v", paths)
	}
}
