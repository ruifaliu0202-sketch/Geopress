package mediaaccountops

import (
	"errors"
	"fmt"
	"testing"

	"geopress/backend/internal/model"
)

func TestWorkspaceRolePermissions(t *testing.T) {
	for _, role := range []string{"owner", "admin", "editor", "viewer"} {
		if !CanRead(role) {
			t.Fatalf("%s should be able to read", role)
		}
	}
	if !CanMutate("owner") || !CanMutate("admin") || CanMutate("editor") || CanMutate("viewer") {
		t.Fatal("topology mutation roles are incorrect")
	}
	if !CanBulkAction("editor", ActionRequestSync) || CanBulkAction("editor", ActionAssignGroup) || CanBulkAction("viewer", ActionRequestSync) {
		t.Fatal("bulk action role boundary is incorrect")
	}
}

func TestValidateParentRejectsCrossWorkspaceAndCycles(t *testing.T) {
	accounts := []model.MediaAccount{
		{ID: "a", WorkspaceID: "w1", ParentAccountID: ""},
		{ID: "b", WorkspaceID: "w1", ParentAccountID: "a"},
		{ID: "c", WorkspaceID: "w2"},
	}
	if err := ValidateParent(accounts, "w1", "a", "b"); !errors.Is(err, ErrParentCycle) {
		t.Fatalf("cycle error=%v", err)
	}
	if err := ValidateParent(accounts, "w1", "a", "c"); !errors.Is(err, ErrCrossWorkspace) {
		t.Fatalf("cross-workspace parent error=%v", err)
	}
	if err := ValidateParent(accounts, "w1", "b", "a"); err != nil {
		t.Fatalf("valid parent rejected: %v", err)
	}
}

func TestValidateBulkRequestRejectsAuthorizationAndInvalidTargets(t *testing.T) {
	if err := ValidateBulkRequest(BulkRequest{Action: "bulk_authorize", Targets: []BulkTarget{{AccountID: "a", Version: 1}}}); !errors.Is(err, ErrBulkAuth) {
		t.Fatalf("bulk authorization error=%v", err)
	}
	if err := ValidateBulkRequest(BulkRequest{Action: ActionAssignGroup, Group: "g", Targets: []BulkTarget{{AccountID: "a", Version: 1}, {AccountID: "a", Version: 1}}}); err == nil {
		t.Fatal("duplicate target was accepted")
	}
	if err := ValidateBulkRequest(BulkRequest{Action: ActionRequestSync, SyncType: "full", Targets: []BulkTarget{{AccountID: "a", Version: 1}}}); err != nil {
		t.Fatalf("valid sync request rejected: %v", err)
	}
	targets := make([]BulkTarget, MaxBulkTargets+1)
	for index := range targets {
		targets[index] = BulkTarget{AccountID: fmt.Sprintf("account-%d", index), Version: 1}
	}
	if err := ValidateBulkRequest(BulkRequest{Action: ActionRequestSync, SyncType: "full", Targets: targets[:MaxBulkTargets]}); err != nil {
		t.Fatalf("bulk request at %d-target limit was rejected: %v", MaxBulkTargets, err)
	}
	if err := ValidateBulkRequest(BulkRequest{Action: ActionRequestSync, SyncType: "full", Targets: targets}); err == nil {
		t.Fatalf("bulk request with %d targets was accepted", len(targets))
	}
}

func TestBulkRequestHashIsStableAndBoundToPayload(t *testing.T) {
	request := BulkRequest{Action: ActionAssignGroup, Group: "brand", Targets: []BulkTarget{{AccountID: "a", Version: 1}}}
	if RequestHash(request) != RequestHash(request) {
		t.Fatal("request hash is not stable")
	}
	changed := request
	changed.Group = "region"
	if RequestHash(request) == RequestHash(changed) {
		t.Fatal("request hash did not bind group")
	}
}
