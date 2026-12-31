// =============================================================================
// (c) 2026 Caldera Technologies Ltd.
// Proprietary and confidential.
// Unauthorized copying or distribution is prohibited.
// =============================================================================
//
// CHANGELOG (2026-12-27, v1.27.0 pending, platformxe#14): created.
// =============================================================================

package platformxe

import "testing"

func TestIdentityDemoResolve(t *testing.T) {
	const path = "/api/v1/identity/demo-resolve"
	sent := map[string]interface{}{"type": "BVN", "value": "22222222222"}

	c, _ := answering(t, "POST", path, sent, 200, succeeded(map[string]interface{}{
		"resolved": true, "type": "BVN", "confidence": 0.9, "name": "J*** D***",
		"matched": map[string]interface{}{"bvn": true, "phone": true},
	}))
	got, err := c.Identity.DemoResolve("BVN", "22222222222")
	if err != nil || !got.Resolved || got.Confidence != 0.9 || got.Name == nil || *got.Name != "J*** D***" {
		t.Fatalf("DemoResolve = %+v, %v", got, err)
	}
	if got.Matched == nil || *got.Matched != (DemoResolveMatched{BVN: true, Phone: true}) {
		t.Errorf("matched = %+v", got.Matched)
	}

	c, _ = answering(t, "POST", path, sent, 200, succeeded(map[string]interface{}{
		"resolved": false, "type": "BVN", "message": "No identity matched that number.",
	}))
	got, err = c.Identity.DemoResolve("BVN", "22222222222")
	if err != nil || got.Resolved || got.Matched != nil || got.Message == "" {
		t.Errorf("DemoResolve without a match = %+v, %v", got, err)
	}

	c, calls := answering(t, "POST", path, sent, 503, refused("X", nil))
	if _, err = c.Identity.DemoResolve("BVN", "22222222222"); err == nil || *calls != 1 {
		t.Errorf("after a 503: %d calls, error %v", *calls, err)
	}
}
