// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#31): created.
// 2026-12-29, version not set yet, platformxe#15: ListAttachments.
// =============================================================================

package platformxe

import "testing"

func TestThreadsAddParticipantRejoin(t *testing.T) {
	const path = "/api/v1/threads/th-1/participants"
	input := AddParticipantInput{Role: "AGENT", ExternalID: "agt-1", DisplayName: "Ada"}
	sent := map[string]interface{}{"role": "AGENT", "externalId": "agt-1", "displayName": "Ada"}

	c, _ := answering(t, "POST", path, sent, 201, succeeded(map[string]interface{}{"id": "tp-1"}))
	if got, err := c.Threads.AddParticipant("th-1", input); err != nil || got.ID != "tp-1" {
		t.Fatalf("AddParticipant = %+v, %v", got, err)
	}

	input.Rejoin, sent["rejoin"] = true, true
	c, _ = answering(t, "POST", path, sent, 201, succeeded(map[string]interface{}{"id": "tp-1"}))
	if got, err := c.Threads.AddParticipant("th-1", input); err != nil || got.ID != "tp-1" {
		t.Fatalf("AddParticipant with Rejoin = %+v, %v", got, err)
	}
}

func TestThreadsListAttachments(t *testing.T) {
	c, _ := answering(t, "GET", "/api/v1/threads/th-1/attachments", nil, 200, succeeded(map[string]interface{}{
		"messages": []interface{}{map[string]interface{}{"messageId": "m-1", "attachments": []interface{}{
			map[string]interface{}{"mimeType": "image/png", "size": 12, "fileId": "f-1"},
			map[string]interface{}{"mimeType": nil, "size": nil, "fileId": nil},
		}}},
		"total": 1, "page": 1, "limit": 20,
	}))
	got, err := c.Threads.ListAttachments("th-1", nil)
	if err != nil || got.Total != 1 || len(got.Messages) != 1 || len(got.Messages[0].Attachments) != 2 {
		t.Fatalf("ListAttachments = %+v, %v", got, err)
	}
	mine, elsewhere := got.Messages[0].Attachments[0], got.Messages[0].Attachments[1]
	if mine.FileID == nil || *mine.FileID != "f-1" || mine.Size == nil || *mine.Size != 12 {
		t.Fatalf("file = %+v", mine)
	}
	if elsewhere.FileID != nil || elsewhere.Size != nil || elsewhere.MimeType != nil {
		t.Fatalf("file stored elsewhere = %+v", elsewhere)
	}
}
