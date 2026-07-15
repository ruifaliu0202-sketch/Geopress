package browseridentity

import (
	"reflect"
	"testing"

	"geopress/backend/internal/model"
)

func TestFromAccountUsesCompatibleDefaults(t *testing.T) {
	binding, err := FromAccount("wks_1", model.MediaAccount{ID: "acc_1"})
	if err != nil {
		t.Fatal(err)
	}
	if binding.Engine != EngineStock || binding.Egress != EgressDatacenterDirect || binding.IdentityRevision != DefaultIdentityRevision {
		t.Fatalf("unexpected binding: %#v", binding)
	}
	if binding.Persona != "" {
		t.Fatalf("default persona should remain environment-owned, got %q", binding.Persona)
	}
}

func TestFromAccountReadsNonSecretSelections(t *testing.T) {
	binding, err := FromAccount("wks_1", model.MediaAccount{
		ID: "acc_1",
		CredentialMeta: map[string]string{
			"browserEngine":           EngineFingerprintDesktop,
			"browserPersona":          "cn_home_linux_desktop",
			"browserIdentityRevision": "v2",
			"browserEgress":           EgressDatacenterDirect,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Binding{
		WorkspaceID: "wks_1", AccountID: "acc_1", Engine: EngineFingerprintDesktop,
		Persona: "cn_home_linux_desktop", IdentityRevision: "v2", Egress: EgressDatacenterDirect,
	}
	if !reflect.DeepEqual(binding, want) {
		t.Fatalf("binding = %#v, want %#v", binding, want)
	}

	args := AppendArgs([]string{"worker.mjs", "--profile-dir", "/tmp/profile"}, binding)
	wantArgs := []string{
		"worker.mjs", "--profile-dir", "/tmp/profile",
		"--workspace-id", "wks_1", "--account-id", "acc_1",
		"--browser-engine", EngineFingerprintDesktop,
		"--browser-identity-revision", "v2",
		"--browser-egress", EgressDatacenterDirect,
		"--browser-persona", "cn_home_linux_desktop",
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}
}

func TestFromAccountRejectsUnknownOrUnsafeSelections(t *testing.T) {
	for _, account := range []model.MediaAccount{
		{ID: "acc_1", CredentialMeta: map[string]string{"browserEngine": "unknown"}},
		{ID: "acc_1", CredentialMeta: map[string]string{"browserEgress": "unknown"}},
		{ID: "acc_1", CredentialMeta: map[string]string{"browserIdentityRevision": "v1\n--flag"}},
	} {
		if _, err := FromAccount("wks_1", account); err == nil {
			t.Fatalf("expected invalid account metadata to fail: %#v", account.CredentialMeta)
		}
	}
}

func TestAppendArgsLeavesManualWorkerArgsUntouchedForZeroBinding(t *testing.T) {
	input := []string{"worker.mjs", "--profile-dir", "/tmp/profile"}
	if got := AppendArgs(input, Binding{}); !reflect.DeepEqual(got, input) {
		t.Fatalf("args = %#v, want %#v", got, input)
	}
}
