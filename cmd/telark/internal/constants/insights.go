package constants

const (
	InsightsUse   = "insights"
	InsightsShort = "Turn the bundled model runtime (Ollama) of Insights on or off, or show it"
	InsightsLong  = "telark insights enable and disable upgrade the release in place, as telark upgrade does: the installed " +
		"chart version and every value the release stores, with only ollama.enabled changed, and the runtime's size with " +
		"enable --profile. telark insights status " +
		"shows the runtime's pods and the Insights settings. Whether the model is downloaded shows in Settings > Insights."
	InsightsEnableUse              = "enable"
	InsightsEnableShort            = "Install the model runtime, then wait for telark check to pass"
	InsightsDisableUse             = "disable"
	InsightsDisableShort           = "Remove the model runtime, keeping its volume and models"
	InsightsStatusUse              = "status"
	InsightsStatusShort            = "Show the model runtime's pods and whether Insights is on, with which model"
	FlagRuntimeChartDirectoryUsage = "A checkout of the installed chart version to use instead of the registry, without the signature check"
	FlagProfile                    = "profile"
	FlagProfileUsage               = "Also set the runtime's size: tiny (2 vCPU nodes, the chart default), cpu4, cpu8 or gpu"
)

// The same values as the profiles in services/analyzer/core/catalog.json, which Settings shows as the Helm equivalent.
const (
	ProfileTiny       = "tiny"
	ProfileCPU4       = "cpu4"
	ProfileCPU8       = "cpu8"
	ProfileGPU        = "gpu"
	ValuesProfileTiny = "ollama.resources.requests.cpu=250m,ollama.resources.requests.memory=1536Mi," +
		"ollama.resources.limits.cpu=2,ollama.ollama.gpu.enabled=false,services.analyzer.env.ANALYZER_NUM_THREAD=2"
	ValuesProfileCPU4 = "ollama.resources.requests.cpu=1,ollama.resources.requests.memory=4Gi," +
		"ollama.resources.limits.cpu=4,ollama.ollama.gpu.enabled=false,services.analyzer.env.ANALYZER_NUM_THREAD=4"
	ValuesProfileCPU8 = "ollama.resources.requests.cpu=2,ollama.resources.requests.memory=8Gi," +
		"ollama.resources.limits.cpu=8,ollama.ollama.gpu.enabled=false,services.analyzer.env.ANALYZER_NUM_THREAD=8"
	ValuesProfileGPU = "ollama.resources.requests.cpu=1,ollama.resources.requests.memory=3Gi," +
		"ollama.resources.limits.cpu=2,ollama.ollama.gpu.enabled=true,services.analyzer.env.ANALYZER_NUM_THREAD=2"
)

const (
	KeyOllama          = "ollama"
	KeyResources       = "resources"
	KeyRequests        = "requests"
	KeyCPU             = "cpu"
	KeyMemory          = "memory"
	ValueRuntime       = "ollama.enabled=%t"
	ValueOldRuntime    = "app.ollama.enabled=null"
	OllamaSelector     = LabelName + SelectorEquals + KeyOllama + "," + LabelInstance + SelectorEquals + ReleaseName
	MsgRuntimeSwitch   = "Setting ollama.enabled=%t on the installed %s, every other value kept.\n"
	MsgRuntimeProfile  = "Setting ollama.enabled=true and the %s runtime profile on the installed %s, every other value kept.\n"
	MsgRuntimeOff      = "The bundled model runtime (Ollama) isn't installed.\n"
	MsgRuntimePods     = "The bundled model runtime (Ollama) has %d of %d pods ready.\n"
	MsgInsightsOn      = "Insights is on, with the model %s.\n"
	MsgInsightsOff     = "Insights is off. Its model is %s.\n"
	RuntimeKeySince    = "0.2.0"
	ErrRuntimeCheckout = "the chart in %s is version %s, not the installed %s: pass a checkout of the installed version"
	ErrRuntimeTooOld   = "the installed %s reads no ollama.enabled, which this command sets: run telark upgrade first"
	ErrRuntimeProfile  = "unknown runtime profile %q: use tiny, cpu4, cpu8 or gpu"
	ErrListRuntime     = "list the model runtime's Deployments in namespace %q: %w"
)
