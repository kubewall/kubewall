import reducer, {
  initialState,
  initializeFilterNamespace,
  resetFilterNamespace,
  updateFilterNamespace
} from './ListTableNamesapceSlice';
import { resetAllStates } from '@/redux/hooks';
import { describe, expect, it } from 'vitest';

const clusterA = { scope: 'default/cluster-a', namespace: 'team-a' };
const clusterB = { scope: 'default/cluster-b', namespace: 'team-b' };

describe('listTableNamespaceSlice', () => {
  it('preselects the kubeconfig context namespace for a cluster', () => {
    const state = reducer(initialState, initializeFilterNamespace(clusterA));

    expect(state.selectedNamespace).toEqual(['team-a']);
    expect(state.scope).toBe(clusterA.scope);
    expect(state.touched).toBe(false);
  });

  it('does not overwrite a user selection in the same cluster', () => {
    let state = reducer(initialState, initializeFilterNamespace(clusterA));
    state = reducer(state, updateFilterNamespace(['kube-system']));
    state = reducer(state, initializeFilterNamespace(clusterA));

    expect(state.selectedNamespace).toEqual(['kube-system']);
  });

  it('does not restore the default after the user clears the filter', () => {
    let state = reducer(initialState, initializeFilterNamespace(clusterA));
    state = reducer(state, resetFilterNamespace());
    state = reducer(state, initializeFilterNamespace(clusterA));

    expect(state.selectedNamespace).toEqual([]);
  });

  it('applies the new default when entering another cluster after a user edit', () => {
    let state = reducer(initialState, initializeFilterNamespace(clusterA));
    state = reducer(state, updateFilterNamespace(['kube-system']));
    state = reducer(state, initializeFilterNamespace(clusterB));

    expect(state.selectedNamespace).toEqual(['team-b']);
    expect(state.scope).toBe(clusterB.scope);
  });

  it('leaves the filter empty when the context has no namespace', () => {
    let state = reducer(initialState, initializeFilterNamespace(clusterA));
    state = reducer(state, initializeFilterNamespace({ scope: clusterB.scope, namespace: '' }));

    expect(state.selectedNamespace).toEqual([]);
  });

  it('keeps a selection made before the cluster metadata finished loading', () => {
    let state = reducer(initialState, updateFilterNamespace(['early-selection']));
    state = reducer(state, initializeFilterNamespace(clusterA));

    expect(state.selectedNamespace).toEqual(['early-selection']);
    expect(state.scope).toBe(clusterA.scope);
  });

  it('resets completely when switching configuration', () => {
    let state = reducer(initialState, initializeFilterNamespace(clusterA));
    state = reducer(state, resetAllStates());

    expect(state).toEqual(initialState);
  });
});
