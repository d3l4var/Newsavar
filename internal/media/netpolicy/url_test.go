package netpolicy

import (
	"context"
	"testing"
)

func TestValidateURLBlocksPrivateIP(t *testing.T) {
	for _, raw := range []string{"http://127.0.0.1/x", "http://10.0.0.1/x", "http://192.168.1.1/x", "http://[::1]/x"} {
		if err := ValidateURL(context.Background(), raw, false); err == nil {
			t.Fatalf("expected URL to be blocked: %s", raw)
		}
	}
}

func TestValidateURLAllowsPrivateWhenExplicitlyEnabled(t *testing.T) {
	if err := ValidateURL(context.Background(), "http://127.0.0.1/x", true); err != nil {
		t.Fatal(err)
	}
}
