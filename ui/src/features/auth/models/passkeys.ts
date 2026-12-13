import type { PublicKeyCredential } from './credentials';
import type { AppDispatch } from '../../../store';
import type { PasskeyDeviceType } from './types';

export interface Passkey {
  id: string;
  credentialId: string;
  deviceName: string;
  deviceType: PasskeyDeviceType;
  creationTimestamp: string;
  lastUsedTimestamp?: string;
  backupEligible?: boolean;
  backupState?: boolean;
  publicKey?: string;
  userId?: string;
}

export interface CreatePasskeyResponse {
  id: string;
  credentialId: string;
  deviceName: string;
  deviceType: PasskeyDeviceType;
  creationTimestamp: string;
}

// Saves the passkey auth holds (a 202) for the pinned bootstrap account, once one it already has co-signs it.
export type CoSignPasskey = (credentialId: string) => Promise<CreatePasskeyResponse>;

export interface EnrollLinkResponse {
  token: string;
  expiresAt: string;
}

export interface UpdatePasskeyRequest {
  deviceName?: string;
  lastUsedTimestamp?: string;
}

export type UpdatePasskeyResponse = Passkey;

export interface DeletePasskeyRequest {
  forceLastDelete?: boolean;
}

export interface DeletePasskeyResponse {
  success: boolean;
  message: string;
}

export interface PasskeysState {
  passkeys: Passkey[];
  details: Passkey | null;
  loading: boolean;
  // Set once the list has arrived: `loading` is false both before the first fetch and after it.
  loaded: boolean;
  error: string | null;
}

export interface CreatePasskeyParams {
  credential: PublicKeyCredential;
  deviceName: string;
  deviceType: PasskeyDeviceType;
  coSign: CoSignPasskey;
  email?: string;
}

export interface PasskeyActionsReturn {
  submitting: boolean;
  handleEdit: (record: Passkey) => void;
  handleDelete: (record: Passkey, forceLastDelete?: boolean) => Promise<void>;
  handleCreate: (values: Record<string, unknown>) => Promise<void>;
  handleUpdate: (values: Record<string, unknown>, selectedPasskey: Passkey | null) => Promise<void>;
}

export interface PasskeyMessageApi {
  success: (content: string) => void;
  error: (content: string) => void;
}

export interface CreatePasskeyHandlerParams {
  deviceName: string;
  coSign: CoSignPasskey;
  dispatch: AppDispatch;
  setSubmitting: (value: boolean) => void;
  message: PasskeyMessageApi;
}

export interface UpdatePasskeyHandlerParams {
  passkey: Passkey;
  deviceName: string;
  dispatch: AppDispatch;
  setSubmitting: (value: boolean) => void;
  message: PasskeyMessageApi;
}

export interface DeletePasskeyHandlerParams {
  passkey: Passkey;
  forceLastDelete: boolean;
  dispatch: AppDispatch;
  message: PasskeyMessageApi;
}

export interface ValidateDeviceNameOptions {
  value: string;
  existingPasskeys: Passkey[];
  isEditMode?: boolean;
  currentDeviceName?: string;
}
