package browseridentity

import (
	"reflect"
	"testing"

	"geopress/backend/internal/model"
)

func TestFromAccountForcesFingerprintDesktopDefaults(t *testing.T) {
	binding, err := FromAccount("wks_1", model.MediaAccount{ID: "acc_1"})
	if err != nil {
		t.Fatal(err)
	}
	if binding.Engine != EngineFingerprintDesktop || binding.Persona != PersonaLinuxDesktop || binding.Egress != EgressLocalDirect || binding.IdentityRevision != DefaultIdentityRevision {
		t.Fatalf("unexpected binding: %#v", binding)
	}
	if binding.IdentityGroup != "" {
		t.Fatalf("default identity group should remain account-scoped, got %q", binding.IdentityGroup)
	}
	if binding.NetworkProfile != "" {
		t.Fatalf("default network profile should be empty, got %q", binding.NetworkProfile)
	}
}

func TestFromAccountReadsNonSecretSelections(t *testing.T) {
	binding, err := FromAccount("wks_1", model.MediaAccount{
		ID: "acc_1",
		CredentialMeta: map[string]string{
			"browserIdentityRevision": "v2",
			"browserIdentityGroup":    "operator_1",
			"browserEgress":           EgressLocalDirect,
			"browserNetworkProfile":  `{"networkClass":"mobile","country":"CN"}`,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := Binding{
		WorkspaceID: "wks_1", AccountID: "acc_1", Engine: EngineFingerprintDesktop,
		Persona: PersonaLinuxDesktop, IdentityRevision: "v2", IdentityGroup: "operator_1", Egress: EgressLocalDirect,
		NetworkProfile: `{"networkClass":"mobile","country":"CN"}`,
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
		"--browser-egress", EgressLocalDirect,
		"--browser-network-profile-json", `{"networkClass":"mobile","country":"CN"}`,
		"--browser-identity-group", "operator_1",
		"--browser-persona", PersonaLinuxDesktop,
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Fatalf("args = %#v, want %#v", args, wantArgs)
	}
}

func TestFromAccountRejectsUnknownOrUnsafeSelections(t *testing.T) {
	for _, account := range []model.MediaAccount{
		{ID: "acc_1", CredentialMeta: map[string]string{"browserEgress": "unknown"}},
		{ID: "acc_1", CredentialMeta: map[string]string{"browserIdentityRevision": "v1\n--flag"}},
			{ID: "acc_1", CredentialMeta: map[string]string{"browserIdentityGroup": "operator\n--flag"}},
			{ID: "acc_1", CredentialMeta: map[string]string{"browserNetworkProfile": "not-json"}},
	} {
		if _, err := FromAccount("wks_1", account); err == nil {
			t.Fatalf("expected invalid account metadata to fail: %#v", account.CredentialMeta)
		}
	}
}

func TestFromAccountIgnoresLegacyEngineAndPersonaSelections(t *testing.T) {
	binding, err := FromAccount("wks_1", model.MediaAccount{
		ID: "acc_1",
		CredentialMeta: map[string]string{
			"browserEngine":  "stock_chromium",
			"browserPersona": "cn_managed_desktop",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if binding.Engine != EngineFingerprintDesktop || binding.Persona != PersonaLinuxDesktop {
		t.Fatalf("legacy selections bypassed forced runtime: %#v", binding)
	}
}

func TestAppendArgsLeavesManualWorkerArgsUntouchedForZeroBinding(t *testing.T) {
	input := []string{"worker.mjs", "--profile-dir", "/tmp/profile"}
	if got := AppendArgs(input, Binding{}); !reflect.DeepEqual(got, input) {
		t.Fatalf("args = %#v, want %#v", got, input)
	}
}
