package infisical

import (
	"context"
	"testing"
)

func TestBindingStoreRoundTripAndIdentityIsolation(t *testing.T) {
	t.Setenv("ONE_HOME", t.TempDir())
	ctx := context.Background()

	b1 := GlobalLocation{SiteURL: "https://a.example", UserID: "u1", OrganizationID: "o1", ProjectID: "p1", ProjectName: "P1", DefaultEnvironment: "dev"}
	b2 := GlobalLocation{SiteURL: "https://b.example", UserID: "u2", OrganizationID: "o2", ProjectID: "p2", ProjectName: "P2", DefaultEnvironment: "prod"}
	if err := saveBinding(ctx, b1); err != nil {
		t.Fatalf("saveBinding b1 failed: %v", err)
	}
	if err := saveBinding(ctx, b2); err != nil {
		t.Fatalf("saveBinding b2 failed: %v", err)
	}
	loaded, err := loadBinding(ctx, b1.SiteURL, b1.UserID, b1.OrganizationID)
	if err != nil || loaded == nil || *loaded != b1 {
		t.Fatalf("loadBinding b1 = (%+v, %v), want %+v", loaded, err, b1)
	}
	// Unknown authenticated identity must not fall back to b2's active binding.
	other, err := loadBinding(ctx, "https://c.example", "u3", "o3")
	if err != nil || other != nil {
		t.Fatalf("loadBinding unknown identity = (%+v, %v), want (nil, nil)", other, err)
	}
	// Unauthenticated lookup returns the most recently active binding.
	active, err := loadBinding(ctx, "", "", "")
	if err != nil || active == nil || *active != b2 {
		t.Fatalf("loadBinding active = (%+v, %v), want %+v", active, err, b2)
	}
}
