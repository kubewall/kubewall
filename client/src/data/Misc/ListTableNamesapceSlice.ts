import { PayloadAction, createSlice } from '@reduxjs/toolkit';
import { resetAllStates } from '@/redux/hooks';

type InitialState = {
  selectedNamespace: string[];
  // Identifies the kubeconfig context the state belongs to. The filter is
  // re-initialised from that context's namespace whenever the user enters a
  // different cluster, even if they had changed the filter for the previous one.
  scope: string | null;
  // Whether the user has edited or cleared the filter for this scope. A default
  // namespace is only a starting point and must not override that choice.
  touched: boolean;
};

const initialState: InitialState = {
  selectedNamespace: [],
  scope: null,
  touched: false
};

const listTableNamespaceSlice = createSlice({
  name: 'listTableNamespace',
  initialState,
  reducers: {
    initializeFilterNamespace: (state, action: PayloadAction<{ scope: string; namespace: string }>) => {
      const { scope, namespace } = action.payload;

      if (state.scope !== scope) {
        // Preserve a selection made before the cluster metadata finished
        // loading, but reset a user's selection from a previously viewed cluster.
        const selectedBeforeScopeWasKnown = state.scope === null && state.touched;
        state.scope = scope;
        if (!selectedBeforeScopeWasKnown) {
          state.touched = false;
        }
      }

      if (!state.touched) {
        state.selectedNamespace = namespace ? [namespace] : [];
      }
    },
    updateFilterNamespace: (state, action: PayloadAction<string[]>) => {
      state.selectedNamespace = action.payload;
      state.touched = true;
    },
    resetFilterNamespace: (state) => {
      state.selectedNamespace = [];
      state.touched = true;
    }
  },
  extraReducers: (builder) => {
    builder.addCase(resetAllStates, () => initialState);
  },
});

export default listTableNamespaceSlice.reducer;
const { initializeFilterNamespace, resetFilterNamespace, updateFilterNamespace } = listTableNamespaceSlice.actions;
export { initialState, initializeFilterNamespace, updateFilterNamespace, resetFilterNamespace };
