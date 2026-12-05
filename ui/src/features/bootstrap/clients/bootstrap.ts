import { Client, authApiClient, exporterApiClient } from '../../../api';
import { Endpoints } from '../../../constants';
import type { ResourceDetailsResponse } from '../../../interfaces/http';
import type { LoginStartResponse, PublicKeyCredential } from '../../auth/models';
import type { AssertionAction, BootstrapStatus } from '../models/bootstrap';

export const getBootstrapStatus = async (): Promise<BootstrapStatus> => {
  const { path, method } = Endpoints.BOOTSTRAP.GET;
  const response = await Client<ResourceDetailsResponse<BootstrapStatus>>(exporterApiClient, path, {
    method,
  });
  return response.data;
};

export const setAuthAlerts = async (notifyAdmins: boolean): Promise<void> => {
  const { path, method } = Endpoints.AUTH.AUTH_ALERTS;
  await Client<unknown>(authApiClient, path, { method, data: { notifyAdmins } });
};

// Shaped like login/start: the options carry the challenge, bound to this request and this action.
export const startAssertion = async (
  requestId: string,
  action: AssertionAction,
): Promise<LoginStartResponse> => {
  const { path, method } = Endpoints.BOOTSTRAP.ASSERT_START(requestId);
  return await Client<LoginStartResponse>(authApiClient, path, { method, data: { action } });
};

export const finishAssertion = async <T>(
  requestId: string,
  action: AssertionAction,
  credential: PublicKeyCredential,
): Promise<T> => {
  const { path, method } = Endpoints.BOOTSTRAP.ASSERT_FINISH(requestId);
  return await Client<T>(authApiClient, path, {
    method,
    data: { ...credential, action },
  });
};
