// Which optional features this install runs. Absent or unreadable counts as off.
export interface AuthConfigCapabilities {
  rbac: boolean;
  protectionPlans: boolean;
}

export interface AuthConfigData {
  selfRegistrationEnabled: boolean;
  oidcEnabled: boolean;
  googleClientID?: string;
  capabilities?: Partial<AuthConfigCapabilities>;
}

export interface AuthConfigResponse {
  status: number;
  operation: string;
  message: string;
  data: AuthConfigData;
}

export interface AuthConfigState {
  initialized: boolean;
  loading: boolean;
  error: string | null;
  data: AuthConfigData | null;
}
