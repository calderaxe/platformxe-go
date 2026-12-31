// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
//
// CHANGELOG (2026-11-20, v1.13.0 pending, fidelity register): ReorderFiles
// sends PATCH, the only method /api/v1/storage/media/files/reorder takes (it
// sent POST: every call was a 405).
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#86):
// - SignUpload sends mimeType (it sent contentType: every call was a 400), and
//   SignUploadRequest takes the module and entity too.
// - RegisterFile sends what the register route needs. RegisterURL sends only
//   the url, which the route always refuses, and is deprecated.
// - Upload and BatchUpload answer what the routes send (see types.go). They wait
//   at least 65 s and 305 s, and are sent again only after a 429;
//   UploadWithIdempotencyKey may be sent again. RegisterFile waits at least 65 s.
// - GetFile and DeleteFile escape the id.
// =============================================================================

package platformxe

import "time"

// StorageService handles media file storage operations.
type StorageService struct {
	client *Client
}

// GetProcessor returns the storage processor configuration.
func (s *StorageService) GetProcessor() (*ProcessorConfig, error) {
	var result ProcessorConfig
	err := s.client.doRequestTyped("GET", "/api/v1/storage/processor", nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateProcessor updates the storage processor configuration.
func (s *StorageService) UpdateProcessor(input map[string]interface{}) (*ProcessorConfig, error) {
	var result ProcessorConfig
	err := s.client.doRequestTyped("PUT", "/api/v1/storage/processor", input, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// SignUpload answers a URL to send the file to yourself. It is SignUploadRequest without a module and entity.
func (s *StorageService) SignUpload(filename, contentType string) (*SignUploadResult, error) {
	return s.SignUploadRequest(SignUploadRequest{Filename: filename, MimeType: contentType})
}

// SignUploadRequest answers a URL to send the file to yourself (POST /api/v1/storage/media/sign-upload). PUT the file to
// SignedURL with every header in RequiredHeaders, then call RegisterFile with PublicURL.
func (s *StorageService) SignUploadRequest(req SignUploadRequest) (*SignUploadResult, error) {
	var result SignUploadResult
	err := s.client.doRequestTyped("POST", "/api/v1/storage/media/sign-upload", req, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// RegisterFile records a file you sent to a signed URL (POST /api/v1/storage/media/register). A file hosted elsewhere is
// refused.
//
// Registering the same file again answers its record with AlreadyRegistered true and adds nothing. ErrCodeRegisterConflict
// (409): the path is recorded with another type or size.
//
// It waits at least 65 s, as the API checks a video and converts a HEIC image. No answer is an error, even with FailOpen.
func (s *StorageService) RegisterFile(req RegisterFileRequest) (*StorageFile, error) {
	var result StorageFile
	opts := callOptions{timeout: s.client.slowCallTimeout(), noFailOpen: true}
	err := s.client.doRequestTypedOpts("POST", "/api/v1/storage/media/register", req, nil, nil, opts, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// RegisterURL sends only the url.
//
// Deprecated: the API answers it 400, as the file's name, size and type are required. Use RegisterFile. Removal: v2.
func (s *StorageService) RegisterURL(fileURL string) (*StorageFile, error) {
	var result StorageFile
	err := s.client.doRequestTyped("POST", "/api/v1/storage/media/register", map[string]interface{}{"url": fileURL}, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ListFiles returns one record's files, in display order. The "module" and "entityId" params are both required; the API
// reads no others.
func (s *StorageService) ListFiles(params map[string]string) (*StorageFileListResponse, error) {
	var result StorageFileListResponse
	err := s.client.doRequestTyped("GET", "/api/v1/storage/media/files", nil, params, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// GetFile returns a media file by ID.
func (s *StorageService) GetFile(id string) (*StorageFile, error) {
	var result StorageFile
	err := s.client.doRequestTyped("GET", fillPath("/api/v1/storage/media/files/{id}", id), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteFile deletes a media file by ID.
func (s *StorageService) DeleteFile(id string) (*DeleteResult, error) {
	var result DeleteResult
	err := s.client.doRequestTyped("DELETE", fillPath("/api/v1/storage/media/files/{id}", id), nil, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// ReorderFiles updates the display order of media files (PATCH).
func (s *StorageService) ReorderFiles(fileIds []string) (*ReorderFilesResult, error) {
	var result ReorderFilesResult
	err := s.client.doRequestTyped("PATCH", "/api/v1/storage/media/files/reorder", map[string]interface{}{"fileIds": fileIds}, nil, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// Upload uploads one file (POST /api/v1/storage/media/upload).
//
// Keys of input: "module", "entityId", "filename", "mimeType" and "content" (the file as base64), all required, and
// "category" and "metadata". The body may hold about 4.5 MB, so about 3.3 MB of file: use SignUpload for a larger one.
//
// It is sent again only after a 429: after no answer or a 5xx the file may have been stored. No answer is an error, even
// with FailOpen. With UploadWithIdempotencyKey the client may send it again.
func (s *StorageService) Upload(input map[string]interface{}) (*UploadResult, error) {
	return s.UploadWithIdempotencyKey(input, "")
}

// UploadWithIdempotencyKey is Upload with a key of your own, new for each file (v1.27.0). The client then sends the upload
// again after no answer, and the API stores the file once.
func (s *StorageService) UploadWithIdempotencyKey(input map[string]interface{}, key string) (*UploadResult, error) {
	opts := s.client.slowOnceCallOptions()
	var headers map[string]string
	if key != "" {
		opts.rateLimitRetriesOnly = false
		headers = map[string]string{"x-idempotency-key": key}
	}
	var result UploadResult
	err := s.client.doRequestTypedOpts("POST", "/api/v1/storage/media/upload", input, nil, headers, opts, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}

// BatchUpload uploads 1 to 20 files of one record (POST /api/v1/storage/media/upload/batch).
//
// Keys of input, all required: "module", "entityId" and "files" ([]UploadFile). The files share the body limit of Upload.
// Read Errors: one file that fails does not stop the others.
//
// The files are stored one after another, so it waits at least 305 s. It is sent again only after a 429, and no answer is
// an error, even with FailOpen: look at ListFiles before you send it again.
func (s *StorageService) BatchUpload(input map[string]interface{}) (*BatchUploadResult, error) {
	opts := s.client.slowOnceCallOptions()
	opts.timeout = max(305*time.Second, opts.timeout)
	var result BatchUploadResult
	err := s.client.doRequestTypedOpts("POST", "/api/v1/storage/media/upload/batch", input, nil, nil, opts, &result)
	if err != nil {
		return nil, err
	}
	return &result, nil
}
