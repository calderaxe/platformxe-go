// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#13): created.
// =============================================================================

package platformxe

const (
	mediaProbePath     = "/api/v1/media/probe"
	mediaIngestPath    = "/api/v1/media/ingest"
	mediaIngestJobPath = "/api/v1/media/ingest/{id}"
)

// MediaService checks a video at a URL, and ingests it.
type MediaService struct {
	client *Client
}

// Why a source is refused: APIError.Details["reason"] of ErrCodeProbeFailed,
// APIError.Code of Streaming.Submit, and Metadata["code"] of an ingest job.
const (
	MediaProbeInvalidURL        = "INVALID_URL"
	MediaProbeSourceUnreachable = "SOURCE_UNREACHABLE"
	MediaProbeSourceTooSmall    = "SOURCE_TOO_SMALL"
	MediaProbeSourceNotVideo    = "SOURCE_NOT_VIDEO"
	MediaProbeSourceUnreadable  = "SOURCE_UNREADABLE"
)

// MediaProbeRequest is the body of Media.Probe.
type MediaProbeRequest struct {
	// SourceURL is a public https URL.
	SourceURL string `json:"sourceUrl"`
	// Mode is "strict" (the default) or "soft", which lets a source through
	// when the network fails, as Container "unknown".
	Mode string `json:"mode,omitempty"`
}

// MediaProbeResult is a source that passed.
type MediaProbeResult struct {
	OK bool `json:"ok"`
	// Container is "mp4", "webm", "avi" or "unknown".
	Container string `json:"container"`
}

// CreateMediaIngestRequest is the body of Media.Ingest.
type CreateMediaIngestRequest struct {
	Module    string `json:"module"`
	EntityID  string `json:"entityId"`
	SourceURL string `json:"sourceUrl"`
	// CallerRef is your own reference, carried to the asset and its webhooks.
	CallerRef string `json:"callerRef,omitempty"`
	MimeType  string `json:"mimeType,omitempty"`
	// SubmitStreaming set to false stops after the check. Nil means true.
	SubmitStreaming *bool `json:"submitStreaming,omitempty"`
}

// MediaIngestJob is one ingest of a video.
type MediaIngestJob struct {
	ID            string  `json:"id"`
	CallerService string  `json:"callerService"`
	Module        string  `json:"module"`
	EntityID      string  `json:"entityId"`
	SourceURL     string  `json:"sourceUrl"`
	CallerRef     *string `json:"callerRef"`
	MimeType      *string `json:"mimeType"`
	// Status ends as "completed", "probe_failed" (the source was refused) or
	// "failed" (it stopped on the way). On the way: "received", "probing",
	// "enhance_skipped", "enhance_queued", "enhance_failed",
	// "streaming_submitted".
	Status               string  `json:"status"`
	EnhanceProvider      *string `json:"enhanceProvider"`
	EnhanceSkippedReason *string `json:"enhanceSkippedReason"`
	// StreamingAssetID is the asset for Streaming.GetAsset.
	StreamingAssetID *string `json:"streamingAssetId"`
	ErrorMessage     *string `json:"errorMessage"`
	// Metadata holds "code", a MediaProbe constant, on "probe_failed", and
	// "streamingStatus", the asset's status when it was made, on a "completed"
	// job that was submitted.
	Metadata  map[string]interface{} `json:"metadata"`
	CreatedAt string                 `json:"createdAt"`
	UpdatedAt string                 `json:"updatedAt"`
}

// Probe checks that a public https URL is a readable video, before you
// register or ingest it (POST /api/v1/media/probe, scope storage:upload).
// Nothing is stored. A source that fails is an *APIError with
// ErrCodeProbeFailed (400), and the reason in Details["reason"]. No answer is
// an error, even with FailOpen.
func (s *MediaService) Probe(req MediaProbeRequest) (*MediaProbeResult, error) {
	opts := callOptions{timeout: s.client.slowCallTimeout(), noFailOpen: true}
	var result MediaProbeResult
	if err := s.client.doRequestTypedOpts("POST", mediaProbePath, req, nil, nil, opts, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// Ingest checks a video at a public https URL and sends it to streaming (POST
// /api/v1/media/ingest, scope storage:upload).
//
// Read Status on the result, with a nil error too. The job comes back for a
// source that was refused: "probe_failed", with the reason in ErrorMessage and
// Metadata["code"]. On "completed", look at Metadata["streamingStatus"] as
// well: "errored" means that streaming did not take the video, and no webhook
// will come.
//
// Each call makes a new job, so the client sends it again only after a 429,
// never after a timeout or a 5xx. No answer is an error, even with FailOpen:
// the job may have been made.
func (s *MediaService) Ingest(req CreateMediaIngestRequest) (*MediaIngestJob, error) {
	opts := s.client.slowOnceCallOptions()
	opts.badRequestData = true
	var result MediaIngestJob
	if err := s.client.doRequestTypedOpts("POST", mediaIngestPath, req, nil, nil, opts, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetIngest returns one of your ingest jobs (GET /api/v1/media/ingest/{id},
// scope storage:read); 404 for any other.
func (s *MediaService) GetIngest(jobID string) (*MediaIngestJob, error) {
	var result MediaIngestJob
	if err := s.client.doRequestTyped("GET", fillPath(mediaIngestJobPath, jobID), nil, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
