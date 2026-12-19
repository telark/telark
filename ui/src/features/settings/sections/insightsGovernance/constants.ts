import { DROPDOWN_EMPTY } from '../../../../constants';

// One flag a line, as a shell reads it: the block stays narrow and the copy runs as is.
export const HELM_UPGRADE =
  'helm upgrade telark oci://ghcr.io/telark/charts/telark -n telark \\\n  --reset-then-reuse-values \\\n  --set ';

// The command block's root class; its parts are styled from it in commandHint.css.
export const COMMAND_BLOCK_CLASS = 'tk-command';

export const INSIGHTS_GOVERNANCE_CONSTANTS = {
  LABELS: {
    AI_INSIGHTS_TITLE: 'Insights',
    AI_INSIGHTS_DESCRIPTION:
      'Rules find incidents and setup issues. A model in your cluster writes the summary, or investigates with read-only tools in deep mode. No data leaves the cluster.',
    ENABLE_AI_LABEL: 'Enabled',
    ENABLE_AI_TOOLTIP:
      'Turns Insights on or off for every application. Turning it on needs a ready model runtime.',
    ENABLE_BLOCKED_HINT_MODEL: 'Install the model first, then turn this on and save.',
    ENABLE_BLOCKED_HINT: 'You can turn this on once the runtime status below reads Ready.',
    AUTO_ANALYZE_LABEL: 'Automatic analysis',
    AUTO_ANALYZE_HINT: 'By default, at most once every 10 minutes per application.',
    AUTO_ANALYZE_TOOLTIP:
      'When on, Telark analyzes an application by itself when an incident starts or the application recovers, by default at most once every 10 minutes per application. When off, an analysis runs only when someone selects Analyze.',
    MODEL_LABEL: 'Model',
    MODELS_EMPTY: DROPDOWN_EMPTY.NONE_FOUND('models'),
    RUNTIME_SECTION_TITLE: 'Model runtime',
    MODEL_HINT: 'Pick a model, check it, then select Save. A change applies from the next run.',
    MODEL_HINT_DEEP:
      'Pick a model that supports tool calling, check it, then select Save. A change applies from the next run.',
    MODEL_READY_TOOLTIP: 'This model is installed and ready.',
    ACTIVE_MODEL_LABEL: 'Active model',
    MODEL_DOWNLOAD_LABEL: 'Download size',
    MODEL_NEEDS_LABEL: 'Resources',
    MODEL_LICENSE_LABEL: 'License',
    MODEL_SOURCE_LABEL: 'Source',
    MODEL_DEPRECATED: 'Deprecated',
    MODEL_RECOMMENDED: 'Recommended',
    MODEL_LICENSE_UNKNOWN: 'License unknown',
    MODEL_TIERS: {
      lightweight: 'Lightweight',
      balanced: 'Balanced',
      capable: 'Most capable',
    } as Record<string, string>,
    MODEL_TIER_OTHER: 'Other models',
    MODEL_FIT_LABELS: {
      fits: 'Fits',
      tight: 'Tight',
      needs_memory: 'Needs more memory',
      needs_gpu: 'Needs a GPU',
      needs_disk: 'Not enough disk',
    },
    MODEL_FIT_NOTES: {
      tight:
        'This model needs more memory than the runtime requests. It runs while the node has memory to spare.',
      needs_memory:
        'This model needs much more memory than the runtime requests, and may fail to load.',
      needs_gpu: 'This model needs a GPU, and the runtime has none. It cannot be installed here.',
      needs_disk:
        'The runtime volume has no room for this model. It cannot be installed until the volume is larger.',
    },
    MODEL_NEEDS: (memory: string, gpu: boolean) =>
      gpu ? `About ${memory} of memory and a GPU` : `About ${memory} of memory`,
    MODEL_UNMANAGED_HINT: 'Resources are managed where the runtime runs.',
    MODEL_DIGEST_WARNING:
      'The installed copy is not the one whose license was checked. The tag has moved since.',
    PROFILE_CLI_TEXT: 'Resize the runtime',
    PROFILE_CLI_COMMAND: (profile: string) => `telark insights enable --profile ${profile}`,
    PROFILE_HELM_COMMAND: (set: string[]) => `${HELM_UPGRADE}${set.join(',')}`,
    INSTALL_CONFIRM_TITLE: 'Install this model?',
    INSTALL_CONFIRM_BODY: (model: string, memory: string) =>
      `${model} needs about ${memory} of memory, much more than the runtime requests. It may fail to load, and insights then keep their rule text.`,
    INSTALL_CONFIRM_NOTE: (command: string) =>
      `To give the runtime more memory first, run ${command}.`,
    RUNTIME_REASONS: {
      insufficient_memory:
        'The model needs more memory than the runtime has free, so insights keep their rule text.',
      insufficient_disk: 'The runtime volume has no room for this model.',
      disk_full: 'The runtime volume is full.',
      pull_failed: 'The download failed. Telark tries again.',
    } as Record<string, string>,
    MODE_LABELS: {
      fast: 'Fast (rules + short narration)',
      deep: 'Deep (multi-step investigation)',
    },
    AIR_GAPPED_HINT:
      'Model downloads are disabled for this release (air-gapped). Load the model on the runtime volume, then pick it here.',
    RUNTIME_MODE_TITLE: 'Analysis mode',
    INSTALL_MODEL_BUTTON: 'Install model',
    VALIDATE_BUTTON: 'Check model',
    RUNTIME_STATUS_TITLE: 'Runtime status',
    RUNTIME_STATE_LABELS: {
      absent: 'Not installed',
      unreachable: 'Unreachable',
      model_missing: 'Model not installed',
      pulling: 'Installing model…',
      unsupported: 'Model does not support tools',
      ready: 'Ready',
    },
    CLI_HINT_TEXT: 'Enable the runtime',
    NOT_INSTALLED_TITLE: 'The analyzer is not installed',
    NOT_INSTALLED_COMMAND_TEXT: 'Install the analyzer',
    NOT_INSTALLED_HELM_COMMAND: `${HELM_UPGRADE}services.analyzer.enabled=true \\
  --set ollama.enabled=true`,
    NOT_INSTALLED_HINT:
      'Insights need the analyzer. Install it with the telark CLI, then turn Insights on here.',
    CLI_HINT_COMMAND: 'telark insights enable',
    COMMAND_TABS: { CLI: 'telark CLI', HELM: 'Helm' },
    HELM_HINT_COMMAND: `${HELM_UPGRADE}ollama.enabled=true`,
    COPY_BUTTON: 'Copy',
    SAVE_BUTTON: 'Save',
    SAVE_PULLING_TOOLTIP: 'Available once the model installation finishes.',
    DISCOVERY_SCOPE_TITLE: 'Discovery scope',
    DISCOVERY_SCOPE_DESCRIPTION: 'Scope discovery and insights by namespace.',
    NAMESPACES_TITLE: 'Excluded namespaces',
    NAMESPACES_SELECTOR_PLACEHOLDER: 'Select namespaces…',
    NAMESPACES_EMPTY: DROPDOWN_EMPTY.NONE_FOUND('namespaces'),
    NAMESPACES_IMPACT_NOUN: 'application',
    NAMESPACES_IMPACT_HIDDEN: 'will be hidden',
    NAMESPACES_IMPACT_REVEALED: 'will be revealed',
    CUSTOM_OPTION: 'Custom',
    SNAPSHOTS_MAX_PER_APP_LABEL: 'Maximum snapshots per application',
    SNAPSHOTS_MAX_PER_APP_HINT:
      'Telark saves a snapshot before each change and keeps the most recent ones, up to this number. Older snapshots are deleted: their changes stay in the history, but you can no longer compare or roll back to them. For applications in several namespaces, the limit applies per namespace. A new limit applies from the next change.',
    SNAPSHOTS_LOWER_HINT: 'Lowering the limit deletes the oldest snapshots beyond it.',
    SNAPSHOTS_LOWER_CONFIRM_TITLE: (n: number) => `Lower the limit to ${n}?`,
    SNAPSHOTS_LOWER_CONFIRM_BODY: (n: number) =>
      `Telark then deletes each application's oldest snapshots beyond ${n}. You can no longer compare or roll back to them.`,
    SNAPSHOTS_LOWER_CONFIRM_OK: 'Lower limit',
    EDIT_DISCOVERY_CONFIG_PERMISSION_DENIED:
      'You do not have permission to edit discovery scope settings',
    EDIT_SNAPSHOT_STORAGE_PERMISSION_DENIED:
      'You do not have permission to edit snapshot storage settings',
    CONTROL_AI_INSIGHTS_PERMISSION_DENIED: 'You do not have permission to manage Insights settings',
    SNAPSHOT_STORAGE_TITLE: 'Snapshot storage',
    SNAPSHOT_STORAGE_DESCRIPTION:
      'Storage usage and retention controls for snapshots, which share one volume with reports.',
    SNAPSHOT_STORAGE_LOADING: 'Loading snapshot storage...',
    SNAPSHOT_STORAGE_NO_ACCESS: 'You do not have permission to view snapshot storage usage',
    SNAPSHOT_STORAGE_CONSUMED: 'Consumed',
    SNAPSHOT_STORAGE_AVAILABLE: 'Available',
    SNAPSHOT_STORAGE_USAGE_LABEL: 'Usage',
    SNAPSHOT_STORAGE_TOTAL_SNAPSHOTS: 'Total snapshots',
    REPORT_STORAGE_TITLE: 'Report storage',
    REPORT_STORAGE_DESCRIPTION:
      'Storage usage for protection plan reports, which share one volume with snapshots.',
    REPORT_STORAGE_LOADING: 'Loading report storage...',
    REPORT_STORAGE_NO_ACCESS: 'You do not have permission to view report storage usage',
    REPORT_STORAGE_TOTAL_REPORTS: 'Total reports',
  },
  MESSAGES: {
    MODEL_VALID: 'Model is ready.',
    MODEL_LACKS_TOOLS: 'This model cannot use tools. Pick another.',
    PULL_STARTED: 'Model installation started.',
    PULL_FAILED: 'Failed to start the model installation.',
    MODEL_NOT_INSTALLED: 'This model is not installed yet. Use Install model.',
    INVALID_MODEL_NAME: 'Enter a model tag such as granite4:350m.',
    CHECK_FAILED: 'Could not check the model.',
    COPIED: 'Command copied.',
    COPY_FAILED: 'Could not copy the command.',
    SAVE_SUCCESS: 'Settings saved.',
    SAVE_FAILED: 'Failed to save settings.',
    NAMESPACES_LOAD_FAILED: 'Failed to load namespaces.',
    PLATFORM_SAVE_SNAPSHOTS_SUCCESS: 'Snapshots saved.',
    PLATFORM_SAVE_SNAPSHOTS_FAILED: 'Failed to save snapshots.',
    SNAPSHOT_STORAGE_LOAD_FAILED: 'Failed to load snapshot storage.',
    REPORT_STORAGE_LOAD_FAILED: 'Failed to load report storage.',
  },
  // The "Custom" choice of the snapshots-per-app select, beside the numeric presets.
  SNAPSHOTS_CUSTOM_VALUE: 'custom',
  MODELS: {
    DEFAULT: 'granite4:350m-h',
    NAME_PATTERN: /^[a-z0-9][a-z0-9._-]*(:[a-z0-9._-]+)?$/,
    SOURCE_URL: 'https://ollama.com/library/',
    TIER_ORDER: ['lightweight', 'balanced', 'capable'],
    BYTES_PER_GB: 1e9,
    BYTES_PER_MB: 1e6,
    MIB_PER_GIB: 1024,
    FACTS_SEPARATOR: ' · ',
    // The picker's options are two lines tall, so its list shows fewer rows than antd's default.
    LIST_HEIGHT: 320,
  },
} as const;
