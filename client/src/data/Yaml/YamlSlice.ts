import { RawRequestError } from '../kwFetch';
import { createSlice } from '@reduxjs/toolkit';
import { resetAllStates } from '@/redux/hooks';

type InitialState = {
  loading: boolean;
  yamlData: string;
  error: RawRequestError | null;
};


const initialState: InitialState = {
  loading: true,
  yamlData: '',
  error: null,
};

// The server base64-encodes the YAML bytes. `atob` yields a binary string,
// one char per byte, so decoding it directly turns any UTF-8 content (e.g.
// Chinese characters inside a ConfigMap value) into mojibake. Rebuild the
// bytes and let TextDecoder decode them as UTF-8.
const decodeBase64Utf8 = (data: string) => {
  const binary = atob(data);
  const bytes = Uint8Array.from(binary, (char) => char.charCodeAt(0));
  return new TextDecoder().decode(bytes);
};

const yamlSlice = createSlice({
  name: 'yaml',
  initialState,
  reducers: {
    updateYamlDetails: (state, action) => {
      state.yamlData = decodeBase64Utf8(action.payload.data);
      state.loading = false;
    },
    resetYamlDetails: () => {
      return initialState;
    }
  },
  extraReducers: (builder) => {
    builder.addCase(resetAllStates, () => initialState);
  },
});

const { updateYamlDetails, resetYamlDetails } = yamlSlice.actions;
export default yamlSlice.reducer;
export { initialState, updateYamlDetails, resetYamlDetails};
