import { useAppDispatch, useAppSelector } from '@/redux/hooks';

import { RootState } from '@/redux/store';
import { initializeFilterNamespace } from '@/data/Misc/ListTableNamesapceSlice';
import { useEffect } from 'react';

// Seeds the list namespace filter from the selected kubeconfig context. This
// mirrors kubectl's default namespace without forcing the user to pick it from
// the toolbar. The slice remembers user edits, so the default is applied only
// for a cluster the user has just entered.
export function useDefaultNamespaceFilter(configName: string, clusterName: string): void {
  const dispatch = useAppDispatch();
  const hasCluster = useAppSelector((state: RootState) => Boolean(
    clusterName && state.clusters.clusters.kubeConfigs?.[configName]?.clusters?.[clusterName]
  ));
  const contextNamespace = useAppSelector((state: RootState) => (
    state.clusters.clusters.kubeConfigs?.[configName]?.clusters?.[clusterName]?.namespace ?? ''
  ).trim());

  useEffect(() => {
    if (!hasCluster) return;
    dispatch(initializeFilterNamespace({
      scope: `${configName}/${clusterName}`,
      namespace: contextNamespace,
    }));
  }, [configName, clusterName, contextNamespace, hasCluster, dispatch]);
}
