package setup

import "sort"

// FleetSettingsFields lists the top-level fields a fleet copy carries for one
// settings file, sorted.
func FleetSettingsFields(agent, base string) []string {
	policy := fleetSettingsPolicy(agent, base)
	var out []string
	if policy.Selection != "include" {
		return out
	}
	for _, field := range policy.Fields {
		if field.State == "include" {
			out = append(out, field.Path)
		}
	}
	sort.Strings(out)
	return out
}

func ResolveProfileSnapshot(name, dir string) (string, error) {
	_, revision, err := LoadProfile(name, dir, 0)
	if err != nil {
		return "", err
	}
	return revision.SnapshotID, nil
}

// OpenSetupSnapshot opens and verifies a sealed setup snapshot payload.
func OpenSetupSnapshot(data []byte, password string) (SetupSnapshot, error) {
	snapshot, _, err := openSetupSnapshot(data, password)
	return snapshot, err
}
