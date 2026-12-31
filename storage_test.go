// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#86): created. What the
// storage media methods send, and that they read what the routes answer.
// =============================================================================

package platformxe

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

// storageCall answers data to one call, and checks its method, path and body.
func storageCall(t *testing.T, method, path string, body map[string]interface{}, data interface{}) *StorageService {
	t.Helper()
	srv := newTestServer(t, func(r *http.Request) {
		if r.Method != method || r.URL.Path != path {
			t.Errorf("request = %s %s, want %s %s", r.Method, r.URL.Path, method, path)
		}
		if body == nil {
			return
		}
		if got := decodeJSONBody(t, r); !reflect.DeepEqual(got, body) {
			t.Errorf("body = %v, want %v", got, body)
		}
	}, data)
	t.Cleanup(srv.Close)
	return NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL}).Storage
}

func TestStorageSignUpload(t *testing.T) {
	const path = "/api/v1/storage/media/sign-upload"
	answer := map[string]interface{}{
		"signedUrl": "https://s.test/put", "path": "t/a.mp4", "publicUrl": "https://s.test/a.mp4", "bucket": "media",
		"provider": "azure", "requiredHeaders": map[string]string{"x-type": "Block"},
	}
	got, err := storageCall(t, "POST", path, map[string]interface{}{"filename": "a.mp4", "mimeType": "video/mp4"}, answer).
		SignUpload("a.mp4", "video/mp4")
	if err != nil {
		t.Fatal(err)
	}
	want := &SignUploadResult{
		SignedURL: "https://s.test/put", Path: "t/a.mp4", PublicURL: "https://s.test/a.mp4", Bucket: "media",
		Provider: "azure", RequiredHeaders: map[string]string{"x-type": "Block"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("answer = %+v, want %+v", got, want)
	}

	body := map[string]interface{}{"filename": "a.mp4", "mimeType": "video/mp4", "module": "properties", "entityId": "p1"}
	req := SignUploadRequest{Filename: "a.mp4", MimeType: "video/mp4", Module: "properties", EntityID: "p1"}
	if _, err := storageCall(t, "POST", path, body, answer).SignUploadRequest(req); err != nil {
		t.Fatal(err)
	}
}

func TestStorageRegisterFile(t *testing.T) {
	const path = "/api/v1/storage/media/register"
	body := map[string]interface{}{
		"url": "https://s.test/a.mp4", "originalFilename": "a.mp4", "fileSize": 70000.0, "mimeType": "video/mp4",
	}
	req := RegisterFileRequest{URL: "https://s.test/a.mp4", OriginalFilename: "a.mp4", FileSize: 70000, MimeType: "video/mp4"}
	answer := map[string]interface{}{
		"id": "f1", "module": "media", "entityId": "general", "fileSize": 70000, "providerKey": "t/a.mp4",
		"mediaType": "VIDEO", "streamingAssetId": "s1", "alreadyRegistered": true,
	}
	got, err := storageCall(t, "POST", path, body, answer).RegisterFile(req)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "f1" || got.FileSize != 70000 || got.ProviderKey != "t/a.mp4" || got.MediaType != "VIDEO" ||
		got.StreamingAssetID == nil || *got.StreamingAssetID != "s1" || !got.AlreadyRegistered {
		t.Errorf("answer = %+v", got)
	}

	for key, value := range map[string]interface{}{
		"storagePath": "t/a.mp4", "module": "properties", "entityId": "p1", "width": 1920.0, "height": 1080.0,
		"duration": 12.5, "format": "mp4", "sourceProbed": true,
	} {
		body[key] = value
	}
	req.StoragePath, req.Module, req.EntityID, req.Width, req.Height = "t/a.mp4", "properties", "p1", 1920, 1080
	req.Duration, req.Format, req.SourceProbed = 12.5, "mp4", true
	if _, err := storageCall(t, "POST", path, body, answer).RegisterFile(req); err != nil {
		t.Fatal(err)
	}
}

func TestStorageUpload(t *testing.T) {
	file := map[string]interface{}{
		"id": "f1", "url": "https://s.test/a.png", "publicUrl": "https://s.test/a.png", "providerKey": "t/a.png",
		"storagePath": "t/a.png", "supabasePath": nil, "storageProvider": "AZURE", "mimeType": "image/png", "displayOrder": 2,
		"width": 10, "height": nil, "fileSize": 3, "fileHash": "h", "thumbnailUrl": nil, "moderationStatus": "PENDING",
		"duration": 1.5, "format": "png", "streamingAssetId": nil,
	}
	width, hash, format, storagePath, duration := 10, "h", "png", "t/a.png", 1.5
	want := UploadResult{
		ID: "f1", URL: "https://s.test/a.png", PublicURL: "https://s.test/a.png", ProviderKey: "t/a.png",
		StoragePath: &storagePath, StorageProvider: "AZURE", MimeType: "image/png", DisplayOrder: 2, Width: &width,
		FileSize: 3, FileHash: &hash, ModerationStatus: "PENDING", Duration: &duration, Format: &format,
	}

	input := map[string]interface{}{
		"module": "properties", "entityId": "p1", "filename": "a.png", "mimeType": "image/png", "content": "YWJj",
	}
	got, err := storageCall(t, "POST", "/api/v1/storage/media/upload", input, file).Upload(input)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*got, want) {
		t.Errorf("answer = %+v, want %+v", *got, want)
	}

	body := map[string]interface{}{"module": "properties", "entityId": "p1", "files": []interface{}{
		map[string]interface{}{"filename": "a.png", "mimeType": "image/png", "content": "YWJj", "category": "photo"},
	}}
	answer := map[string]interface{}{"totalUploaded": 1, "uploaded": []interface{}{file}, "errors": []string{"no b.png"}}
	batch, err := storageCall(t, "POST", "/api/v1/storage/media/upload/batch", body, answer).BatchUpload(map[string]interface{}{
		"module": "properties", "entityId": "p1",
		"files": []UploadFile{{Filename: "a.png", ContentType: "image/png", Data: "YWJj", Category: "photo"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(*batch, BatchUploadResult{TotalUploaded: 1, Uploaded: []UploadResult{want}, Errors: []string{"no b.png"}}) {
		t.Errorf("answer = %+v", *batch)
	}
}

func TestStorageListFiles(t *testing.T) {
	srv := newTestServer(t, func(r *http.Request) {
		if got := r.URL.RequestURI(); got != "/api/v1/storage/media/files?entityId=p1&module=properties" {
			t.Errorf("request = %s", got)
		}
	}, map[string]interface{}{"files": []interface{}{
		map[string]interface{}{"id": "f1", "category": "photo", "updatedAt": "2026-12-27T00:00:00.000Z", "metadata": map[string]int{"k": 1}},
	}})
	t.Cleanup(srv.Close)
	got, err := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL}).Storage.ListFiles(map[string]string{
		"module": "properties", "entityId": "p1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || got.Files[0].ID != "f1" || *got.Files[0].Category != "photo" || got.Files[0].UpdatedAt == "" ||
		got.Files[0].Metadata["k"] != 1.0 {
		t.Errorf("answer = %+v", got)
	}
}

func TestStorageUploadsAreNotStoredTwice(t *testing.T) {
	file := map[string]interface{}{"filename": "a.png"}
	for name, tc := range map[string]struct {
		path, key string
		want      int
		call      func(s *StorageService) error
	}{
		"upload": {"/api/v1/storage/media/upload", "", 1, func(s *StorageService) error {
			_, err := s.Upload(file)
			return err
		}},
		"upload with a key": {"/api/v1/storage/media/upload", "k1", 2, func(s *StorageService) error {
			_, err := s.UploadWithIdempotencyKey(file, "k1")
			return err
		}},
		"batch": {"/api/v1/storage/media/upload/batch", "", 1, func(s *StorageService) error {
			_, err := s.BatchUpload(file)
			return err
		}},
		"register": {"/api/v1/storage/media/register", "", 2, func(s *StorageService) error {
			_, err := s.RegisterFile(RegisterFileRequest{})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.URL.Path != tc.path || r.Header.Get("x-idempotency-key") != tc.key {
					t.Errorf("request = %s with key %q", r.URL.Path, r.Header.Get("x-idempotency-key"))
				}
				w.WriteHeader(http.StatusServiceUnavailable)
			}))
			t.Cleanup(srv.Close)
			c := NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, Retries: 1})
			if err := tc.call(c.Storage); err == nil || calls != tc.want {
				t.Errorf("after a 503: %d calls, want %d, error %v", calls, tc.want, err)
			}

			srv.Close()
			c = NewClient(ClientConfig{APIKey: "test", BaseURL: srv.URL, FailOpen: true, DisableRetries: true})
			if err := tc.call(c.Storage); err == nil {
				t.Error("no answer is not an error with FailOpen")
			}
		})
	}
}

func TestStorageFileIDStaysOnePathSegment(t *testing.T) {
	const path = "/api/v1/storage/media/files/a%2Fb%3Fc"
	file := succeeded(map[string]interface{}{"id": "f1"})
	c, _ := answering(t, "GET", path, nil, 200, file)
	if _, err := c.Storage.GetFile("a/b?c"); err != nil {
		t.Error(err)
	}
	c, _ = answering(t, "DELETE", path, nil, 200, file)
	if _, err := c.Storage.DeleteFile("a/b?c"); err != nil {
		t.Error(err)
	}
}
