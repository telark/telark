package constants

const (
	InsightsUse   = "insights"
	InsightsShort = "Turn the bundled model runtime (Ollama) of Insights on or off, or show it"
	InsightsLong  = "telark insights enable and disable upgrade the release in place, as telark upgrade does: the installed " +
		"chart version and every value the release stores, with only ollama.enabled changed. telark insights status " +
		"shows the runtime's pods and the Insights settings. Whether the model is downloaded shows in Settings > Insights."
	InsightsEnableUse              = "enable"
	InsightsEnableShort            = "Install the model runtime, then wait for telark check to pass"
	InsightsDisableUse             = "disable"
	InsightsDisableShort           = "Remove the model runtime, keeping its volume and models"
	InsightsStatusUse              = "status"
	InsightsStatusShort            = "Show the model runtime's pods and whether Insights is on, with which model"
	FlagRuntimeChartDirectoryUsage = "A checkout of the installed chart version to use instead of the registry, without the signature check"
)

const (
	KeyOllama          = "ollama"
	ValueRuntime       = "ollama.enabled=%t"
	ValueOldRuntime    = "app.ollama.enabled=null"
	OllamaSelector     = LabelName + SelectorEquals + KeyOllama + "," + LabelInstance + SelectorEquals + ReleaseName
	MsgRuntimeSwitch   = "Setting ollama.enabled=%t on the installed %s, every other value kept.\n"
	MsgRuntimeOff      = "The bundled model runtime (Ollama) isn't installed.\n"
	MsgRuntimePods     = "The bundled model runtime (Ollama) has %d of %d pods ready.\n"
	MsgInsightsOn      = "Insights is on, with the model %s.\n"
	MsgInsightsOff     = "Insights is off. Its model is %s.\n"
	RuntimeKeySince    = "0.2.0"
	ErrRuntimeCheckout = "the chart in %s is version %s, not the installed %s: pass a checkout of the installed version"
	ErrRuntimeTooOld   = "the installed %s reads no ollama.enabled, which this command sets: run telark upgrade first"
	ErrListRuntime     = "list the model runtime's Deployments in namespace %q: %w"
)
