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
	streamingSubmitPath = "/api/v1/streaming/video/submit"
	streamingAssetPath  = "/api/v1/streaming/video/assets/{id}"
)

// StreamingService sends a video for streaming, and reads its state.
type StreamingService struct {
	client *Client
}

// SubmitStreamingVideoRequest is the body of Streaming.Submit.
type SubmitStreamingVideoRequest struct {
	Module   string `json:"module"`
	EntityID string `json:"entityId"`
	// SourceURL is a public https URL.
	SourceURL string `json:"sourceUrl"`
	// CallerRef is your own reference, carried to the asset and its webhooks.
	CallerRef string `json:"callerRef,omitempty"`
}

// StreamingAsset is a video sent for streaming.
type StreamingAsset struct {
	ID              string   `json:"id"`
	CallerService   string   `json:"callerService"`
	Module          string   `json:"module"`
	EntityID        string   `json:"entityId"`
	SourceURL       string   `json:"sourceUrl"`
	CallerRef       *string  `json:"callerRef"`
	MuxAssetID      *string  `json:"muxAssetId"`
	MuxPlaybackID   *string  `json:"muxPlaybackId"`
	DurationSeconds *float64 `json:"durationSeconds"`
	// Status is "pending", "ready" or "errored".
	Status       string  `json:"status"`
	ErrorMessage *string `json:"errorMessage"`
	SubmittedAt  string  `json:"submittedAt"`
	ReadyAt      *string `json:"readyAt"`
	ErroredAt    *string `json:"erroredAt"`
	UpdatedAt    string  `json:"updatedAt"`
	// PlaybackURLs is set by GetAsset once the video can be played.
	PlaybackURLs *StreamingPlaybackURLs `json:"playbackUrls,omitempty"`
}

// StreamingPlaybackURLs are the addresses at which a video plays.
type StreamingPlaybackURLs struct {
	HLS               string `json:"hls"`
	MP4High           string `json:"mp4High"`
	MP4Medium         string `json:"mp4Medium"`
	MP4Low            string `json:"mp4Low"`
	Thumbnail         string `json:"thumbnail"`
	AnimatedThumbnail string `json:"animatedThumbnail"`
}

// Submit sends a video at a public https URL for streaming (POST
// /api/v1/streaming/video/submit, scope streaming:submit).
//
// It answers at once, normally "pending": wait for the streaming.video.ready or
// streaming.video.errored webhook, or read GetAsset. "errored" here means that
// the streaming provider did not take it. The same Module, EntityID and
// SourceURL again answer the asset that is already pending or ready. A source
// that is not a readable video is an *APIError (400) whose Code is a MediaProbe
// constant.
//
// The client sends it again only after a 429, never after a timeout or a 5xx:
// two at the same moment could make two assets. No answer is an error, even
// with FailOpen.
func (s *StreamingService) Submit(req SubmitStreamingVideoRequest) (*StreamingAsset, error) {
	opts := s.client.slowOnceCallOptions()
	var result StreamingAsset
	if err := s.client.doRequestTypedOpts("POST", streamingSubmitPath, req, nil, nil, opts, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// GetAsset returns one of your assets and, once it can be played, its
// PlaybackURLs (GET /api/v1/streaming/video/assets/{id}, scope
// streaming:read); 404 for any other.
func (s *StreamingService) GetAsset(assetID string) (*StreamingAsset, error) {
	var result StreamingAsset
	if err := s.client.doRequestTyped("GET", fillPath(streamingAssetPath, assetID), nil, nil, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
