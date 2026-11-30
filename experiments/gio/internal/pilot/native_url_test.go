package pilot

import "testing"

func TestNativeBrowserURLKeepsPairingAddressAndRejectsOtherTargets(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1:9173", "http://[::1]:9173", "https://local.example/path?one=two#pair"} {
		u, err := nativeBrowserURL(raw)
		if err != nil || u.String() != raw {
			t.Fatalf("ordinary browser URL %q = %v %v", raw, u, err)
		}
	}
	for _, raw := range []string{"file:///tmp/synthetic.db", "javascript:alert(1)", "http:///missing-host", "--args", "https://a:b@local.example"} {
		if _, err := nativeBrowserURL(raw); err == nil {
			t.Fatalf("accepted unsupported browser URL %q", raw)
		}
	}
}
