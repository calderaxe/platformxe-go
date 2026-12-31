// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-27, v1.27.0 pending): created.
// =============================================================================

package platformxe

import (
	"encoding/json"
	"testing"
)

// The answer of GET /api/v1/threads/inbox, as the route writes it.
const inboxAnswer = `{
  "items": [
    {
      "thread": {"id": "th-1", "channelId": "ch-1", "entityId": "bk-1", "subject": null, "status": "OPEN", "lastMessageAt": "2026-12-01T09:01:00.123Z"},
      "channel": {"slug": "booking", "displayName": "Booking", "entityType": "BOOKING"},
      "unreadCount": 2,
      "lastMessage": {"id": "m-1", "content": "Hello", "type": "TEXT", "createdAt": "2026-12-01T09:01:00.123Z",
        "sender": {"role": "GUEST", "externalId": "u-1", "displayName": "Ada"}}
    },
    {
      "thread": {"id": "th-2", "status": "OPEN"},
      "channel": {"slug": "booking", "displayName": "Booking", "entityType": "BOOKING"},
      "unreadCount": 0,
      "lastMessage": null
    }
  ],
  "total": 2, "page": 1, "limit": 20
}`

func TestInboxResponseHoldsTheThreads(t *testing.T) {
	var got InboxResponse
	if err := json.Unmarshal([]byte(inboxAnswer), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Threads) != 2 || got.Total != 2 {
		t.Fatalf("threads = %d, total = %d; want 2 and 2", len(got.Threads), got.Total)
	}
	first, second := got.Threads[0], got.Threads[1]
	if first.Thread.ID != "th-1" || first.Channel.Slug != "booking" || first.UnreadCount != 2 {
		t.Fatalf("first = %+v", first)
	}
	if first.LastMessage == nil || first.LastMessage.Content != "Hello" || first.LastMessage.Sender == nil || first.LastMessage.Sender.DisplayName != "Ada" {
		t.Fatalf("last message = %+v", first.LastMessage)
	}
	if second.LastMessage != nil {
		t.Fatalf("a thread without a message has %+v", second.LastMessage)
	}
}
