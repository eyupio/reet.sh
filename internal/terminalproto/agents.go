package terminalproto

import (
	"slices"
	"strings"
)

// AdapterDefaultModel is the placeholder model name a chat adapter reports when
// it has no model of its own. No CLI takes it as a real model.
const AdapterDefaultModel = "default"

// AgentsFeature negotiates the expanded agent catalogue and launch fields.
const AgentsFeature = "agents-v2"

// AntigravityFeature keeps the added tool id off the wire to controllers whose
// agents-v2 catalogue predates AGY. Their strict decoders reject unknown ids.
const AntigravityFeature = "antigravity-cli-v1"

func SupportsAntigravity(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == AntigravityFeature {
			return true
		}
	}
	return false
}

// CopilotFeature keeps the copilot tool id off the wire to controllers and
// connectors whose catalogue predates GitHub Copilot. Their strict decoders
// reject unknown ids.
const CopilotFeature = "copilot-cli-v1"

func SupportsCopilot(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == CopilotFeature {
			return true
		}
	}
	return false
}

// EffortLevelsFeature negotiates terminal effort levels beyond low, medium
// and high (xhigh, max). An older peer's validator refuses them.
const EffortLevelsFeature = "effort-levels-v1"

func SupportsEffortLevels(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == EffortLevelsFeature {
			return true
		}
	}
	return false
}

// TerminalProviderFeature negotiates a provider ("source") on a terminal launch.
// A connector that took a provider only for a chat refuses it on a terminal
// session as invalid.
const TerminalProviderFeature = "terminal-provider-v1"

func SupportsTerminalProvider(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == TerminalProviderFeature {
			return true
		}
	}
	return false
}

func SupportsAgents(features string) bool {
	for _, feature := range strings.Split(features, ",") {
		if strings.TrimSpace(feature) == AgentsFeature {
			return true
		}
	}
	return false
}

// launchAgents lists the agents a connector starts under agents-v2, in the
// catalogue's order, and the launch options each preset maps to arguments. It
// mirrors the enabled rows of terminalhost.Catalogue (a test there keeps them
// equal, order included) so the controller can refuse an option before it
// reserves a session, and can list every agent it knows in one order. Disabled
// presets (pi, cursor) are absent until the connector starts them.
var launchAgents = []agentLaunchOptions{
	{id: "claude", efforts: []string{"low", "medium", "high", "xhigh", "max"}, model: true, yolo: true},
	{id: "codex", efforts: moreEfforts, model: true, yolo: true},
	{id: "opencode", model: true, yolo: true},
	{id: "cline", efforts: []string{"low", "medium", "high", "xhigh"}, model: true, provider: true, yolo: true},
	{id: "antigravity", efforts: moreEfforts, model: true, yolo: true},
	{id: "copilot", efforts: moreEfforts, model: true, yolo: true},
}

type agentLaunchOptions struct {
	id string
	// efforts are the levels the preset maps, lightest first.
	efforts []string
	// provider is set when the preset maps a provider (-P/--provider on Cline).
	model, provider, yolo bool
}

var basicEfforts = []string{"low", "medium", "high"}

// moreEfforts adds the two levels beyond high that several CLIs take.
var moreEfforts = []string{"low", "medium", "high", "xhigh", "max"}

// agentOptions is launchAgents by id.
var agentOptions = func() map[string]agentLaunchOptions {
	out := make(map[string]agentLaunchOptions, len(launchAgents))
	for _, a := range launchAgents {
		out[a.id] = a
	}
	return out
}()

// LaunchTools lists the agents started under agents-v2, in the catalogue's
// order. The caller owns the slice.
func LaunchTools() []string {
	out := make([]string, len(launchAgents))
	for i, a := range launchAgents {
		out[i] = a.id
	}
	return out
}

// ValidToolV2 accepts the agents started under agents-v2.
func ValidToolV2(id string) bool {
	_, ok := agentOptions[id]
	return ok
}

// ToolListsModels reports whether a machine has a command that lists this
// agent's models. It mirrors the terminalhost catalogue's ModelList rows, and
// terminalhost's TestToolListsModelsMatchesTheCatalogue pins the two together.
func ToolListsModels(id string) bool { return id == "opencode" }

// ToolTakesProvider reports whether a structured chat of this agent can start
// on a chosen provider. Only Cline reports one.
func ToolTakesProvider(id string) bool { return id == "cline" }

// ToolTakesTerminalProvider reports whether the agent's preset maps a provider
// onto its TUI's own flag, behind terminal-provider-v1. A terminalhost test
// keeps it equal to the catalogue's provider flags.
func ToolTakesTerminalProvider(id string) bool { return agentOptions[id].provider }

// ChatTakesEffort reports whether a structured chat of this agent has an
// effort setting. Cline's chat has none, and a tool with no reviewed chat has
// no chat at all. web/src/lib/catalogue.ts mirrors it as chatEffort.
func ChatTakesEffort(id string) bool { return id != "cline" && ReviewedChatTool(id) }

// ToolTakesEffort reports whether the agent's preset maps an effort level.
func ToolTakesEffort(id string) bool { return len(agentOptions[id].efforts) > 0 }

// ToolEfforts lists the effort levels the agent's preset maps, lightest
// first. The caller owns the slice.
func ToolEfforts(id string) []string { return slices.Clone(agentOptions[id].efforts) }

// ToolTakesEffortLevel reports whether the agent's preset maps effort; the
// empty value, the agent's own default, always passes.
func ToolTakesEffortLevel(id, effort string) bool {
	return effort == "" || slices.Contains(agentOptions[id].efforts, effort)
}

// ToolTakesModel reports whether the agent's preset takes a model.
func ToolTakesModel(id string) bool { return agentOptions[id].model }

// ToolTakesYolo reports whether the agent's preset has a reviewed option that
// skips its own approval prompts. The connector still refuses when the machine
// has YOLO switched off.
func ToolTakesYolo(id string) bool { return agentOptions[id].yolo }
