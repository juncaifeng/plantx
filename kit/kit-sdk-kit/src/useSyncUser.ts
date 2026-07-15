import { useEffect, useRef } from 'react';
import { IAMServiceClient } from '@plantx/kit-sdk-api/iam';
import { useKitContext } from './index.js';

/**
 * Syncs the currently authenticated user with IAM-service on mount.
 *
 * This is useful when MaxKey (or another IdP) is the source of truth for
 * identities: the first time a user opens a PlantX app, their JWT claims are
 * upserted into IAM-service so that platform admins can assign roles and
 * permissions.
 */
export function useSyncUser(provider?: string) {
  const { apiClient, user } = useKitContext();
  const synced = useRef(false);

  useEffect(() => {
    if (!apiClient || !user || synced.current) return;

    const client = new IAMServiceClient(apiClient);
    client
      .syncUserFromJWT(provider ? { provider } : undefined)
      .then(() => {
        synced.current = true;
      })
      .catch((err) => {
        // Non-fatal: the user may not have a valid token yet.
        // eslint-disable-next-line no-console
        console.error('useSyncUser failed', err);
      });
  }, [apiClient, user, provider]);
}
