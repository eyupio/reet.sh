package setup

import "fmt"

func validateSettingsPolicy(policy ComponentExportPolicy, agent, format string, data []byte) error {
	if !supportedFormat(format, agent) {
		return fmt.Errorf("unsupported settings format")
	}
	if policy.Selection == "unsupported" {
		return fmt.Errorf("unsupported settings application")
	}
	object, err := parseSource(data, format)
	if err != nil {
		return err
	}
	selected, _ := selectSettingsContent(object, policy, false)
	if len(object) == 0 || len(selected) != len(object) {
		return fmt.Errorf("settings contain fields excluded by the portable export policy")
	}
	return nil
}
