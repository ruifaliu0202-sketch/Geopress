package browseridentity

import (
	"fmt"
	"regexp"
	"strings"

	"geopress/backend/internal/model"
)

const (
	EngineStock              = "stock_chromium"
	EngineFingerprintDesktop = "fingerprint_desktop_chromium"
	EgressDatacenterDirect   = "datacenter_direct"
	DefaultIdentityRevision  = "v1"
)

var bindingValuePattern = regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,96}$`)

// Binding carries only non-secret browser runtime selections from Go workers to Node.
type Binding struct {
	WorkspaceID      string
	AccountID        string
	Engine           string
	Persona          string
	IdentityRevision string
	Egress           string
}

func FromAccount(workspaceID string, account model.MediaAccount) (Binding, error) {
	workspaceID = strings.TrimSpace(workspaceID)
	accountID := strings.TrimSpace(account.ID)
	if workspaceID == "" || accountID == "" {
		return Binding{}, fmt.Errorf("browser runtime binding requires workspace and account ids")
	}

	metadata := account.CredentialMeta
	binding := Binding{
		WorkspaceID:      workspaceID,
		AccountID:        accountID,
		Engine:           metadataValue(metadata, "browserEngine", EngineStock),
		Persona:          metadataValue(metadata, "browserPersona", ""),
		IdentityRevision: metadataValue(metadata, "browserIdentityRevision", DefaultIdentityRevision),
		Egress:           metadataValue(metadata, "browserEgress", EgressDatacenterDirect),
	}
	if binding.Engine != EngineStock && binding.Engine != EngineFingerprintDesktop {
		return Binding{}, fmt.Errorf("unsupported browser engine %q", binding.Engine)
	}
	if binding.Egress != EgressDatacenterDirect {
		return Binding{}, fmt.Errorf("unsupported browser egress %q", binding.Egress)
	}
	for name, value := range map[string]string{
		"workspace id":      binding.WorkspaceID,
		"account id":        binding.AccountID,
		"identity revision": binding.IdentityRevision,
	} {
		if !bindingValuePattern.MatchString(value) {
			return Binding{}, fmt.Errorf("invalid browser runtime %s", name)
		}
	}
	if binding.Persona != "" && !bindingValuePattern.MatchString(binding.Persona) {
		return Binding{}, fmt.Errorf("invalid browser runtime persona")
	}
	return binding, nil
}

func AppendArgs(args []string, binding Binding) []string {
	result := append([]string(nil), args...)
	if binding.IsZero() {
		return result
	}
	result = append(result,
		"--workspace-id", binding.WorkspaceID,
		"--account-id", binding.AccountID,
		"--browser-engine", binding.Engine,
		"--browser-identity-revision", binding.IdentityRevision,
		"--browser-egress", binding.Egress,
	)
	if binding.Persona != "" {
		result = append(result, "--browser-persona", binding.Persona)
	}
	return result
}

func (binding Binding) IsZero() bool {
	return binding == (Binding{})
}

func metadataValue(metadata map[string]string, key, fallback string) string {
	if value := strings.TrimSpace(metadata[key]); value != "" {
		return value
	}
	return fallback
}
