import { createSlice, type PayloadAction } from '@reduxjs/toolkit';
import type { PageTheme } from '../../constants';
import type { ThemePreference } from './constants';
import { readUserThemePreference } from './utils';

interface ThemeState {
  preference: ThemePreference;
  // The theme on screen, missing until the app root paints one.
  pageTheme?: PageTheme;
}

const initialState: ThemeState = { preference: readUserThemePreference() };

const themeSlice = createSlice({
  name: 'theme',
  initialState,
  reducers: {
    setThemePreference: (state, action: PayloadAction<ThemePreference>) => {
      state.preference = action.payload;
    },
    setPageTheme: (state, action: PayloadAction<PageTheme>) => {
      state.pageTheme = action.payload;
    },
  },
});

export const { setPageTheme, setThemePreference } = themeSlice.actions;
export const themeReducer = themeSlice.reducer;

export const selectThemePreference = (state: { theme: ThemeState }): ThemePreference =>
  state.theme.preference;

export const selectPageTheme = (state: { theme: ThemeState }): PageTheme | undefined =>
  state.theme.pageTheme;
