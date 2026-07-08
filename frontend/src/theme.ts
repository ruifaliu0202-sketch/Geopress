import { alpha, createTheme } from '@mui/material/styles';

export type ThemePreference = 'neutral' | 'sage' | 'ocean' | 'plum';

export const themePreferenceStorageKey = 'geopress.themePreference';

type ThemePreset = {
  label: string;
  primary: string;
  primaryLight: string;
  primaryDark: string;
  secondary: string;
  background: string;
  paper: string;
  surfaceMuted: string;
  text: string;
  textSecondary: string;
  textMuted: string;
  divider: string;
  dividerStrong: string;
  success: string;
  warning: string;
  error: string;
  info: string;
};

export const themePresets: Record<ThemePreference, ThemePreset> = {
  neutral: {
    label: '中性蓝',
    primary: '#2563EB',
    primaryLight: '#DBEAFE',
    primaryDark: '#1D4ED8',
    secondary: '#475569',
    background: '#F7F8FA',
    paper: '#FFFFFF',
    surfaceMuted: '#F3F4F6',
    text: '#111827',
    textSecondary: '#6B7280',
    textMuted: '#9CA3AF',
    divider: '#E5E7EB',
    dividerStrong: '#D1D5DB',
    success: '#16A34A',
    warning: '#D97706',
    error: '#DC2626',
    info: '#0EA5E9',
  },
  sage: {
    label: '鼠尾草绿',
    primary: '#344E41',
    primaryLight: '#9CAF88',
    primaryDark: '#26372D',
    secondary: '#7D946A',
    background: '#FFF8DE',
    paper: '#FFFDF4',
    surfaceMuted: '#F7F5EA',
    text: '#344E41',
    textSecondary: '#61705F',
    textMuted: '#8A9785',
    divider: '#D8DEC9',
    dividerStrong: '#C2CBB2',
    success: '#357A4A',
    warning: '#B07A2A',
    error: '#B54A45',
    info: '#2F6F73',
  },
  ocean: {
    label: '海盐蓝',
    primary: '#1D4E5F',
    primaryLight: '#8BB7BE',
    primaryDark: '#143541',
    secondary: '#A76E48',
    background: '#F6FAF8',
    paper: '#FFFFFF',
    surfaceMuted: '#EFF6F5',
    text: '#1B3A42',
    textSecondary: '#587077',
    textMuted: '#8AA0A4',
    divider: '#D4E2E2',
    dividerStrong: '#BDD1D1',
    success: '#357A4A',
    warning: '#B07A2A',
    error: '#B54A45',
    info: '#2F6F73',
  },
  plum: {
    label: '梅子灰',
    primary: '#5D3E57',
    primaryLight: '#B59BAF',
    primaryDark: '#432C3E',
    secondary: '#5F7D6F',
    background: '#FBF7F4',
    paper: '#FFFFFF',
    surfaceMuted: '#F5EEF2',
    text: '#3F3440',
    textSecondary: '#756875',
    textMuted: '#9A8D99',
    divider: '#E3D8DF',
    dividerStrong: '#D5C5CF',
    success: '#357A4A',
    warning: '#B07A2A',
    error: '#B54A45',
    info: '#426C75',
  },
};

export const productThemeTokens = {
  colors: {
    cream: '#FFF8DE',
    creamPaper: '#FFFDF4',
    creamRaised: '#FFFFFF',
    sage: '#9CAF88',
    sageDeep: '#344E41',
    sageText: '#3A4A3F',
    sageSoft: '#EDF3E6',
    sageBorder: '#D8DEC9',
    tealInfo: '#2F6F73',
    neutralPage: '#F7F8FA',
    neutralSurface: '#FFFFFF',
    neutralSurfaceMuted: '#F3F4F6',
    neutralBorder: '#E5E7EB',
    neutralStrongBorder: '#D1D5DB',
    neutralText: '#111827',
    neutralTextSecondary: '#6B7280',
    neutralTextMuted: '#9CA3AF',
    neutralAction: '#2563EB',
    neutralActionHover: '#1D4ED8',
  },
  shadows: {
    surface: '0 10px 30px rgba(52, 78, 65, 0.08), 0 1px 2px rgba(52, 78, 65, 0.08)',
    raised: '0 18px 42px rgba(52, 78, 65, 0.12), 0 2px 6px rgba(52, 78, 65, 0.08)',
    action: '0 14px 34px rgba(52, 78, 65, 0.22)',
    neutralSurface: '0 1px 2px rgba(15, 23, 42, 0.06)',
    neutralRaised: '0 10px 24px rgba(15, 23, 42, 0.10), 0 1px 2px rgba(15, 23, 42, 0.06)',
    neutralAction: '0 10px 20px rgba(37, 99, 235, 0.18)',
  },
};

const { shadows } = productThemeTokens;

export function createAppTheme(preference: ThemePreference = 'sage') {
  const preset = themePresets[preference] ?? themePresets.sage;
  const surfaceShadow = preference === 'neutral' ? shadows.neutralSurface : shadows.surface;
  const raisedShadow = preference === 'neutral' ? shadows.neutralRaised : shadows.raised;
  const actionShadow =
    preference === 'neutral' ? shadows.neutralAction : `0 14px 34px ${alpha(preset.primary, 0.22)}`;
  return createTheme({
  palette: {
    mode: 'light',
    primary: {
      main: preset.primary,
      light: preset.primaryLight,
      dark: preset.primaryDark,
      contrastText: preset.paper,
    },
    secondary: {
      main: preset.secondary,
      light: alpha(preset.secondary, 0.44),
      dark: preset.secondary,
      contrastText: preset.text,
    },
    success: {
      main: preset.success,
    },
    warning: {
      main: preset.warning,
    },
    error: {
      main: preset.error,
    },
    info: {
      main: preset.info,
    },
    background: {
      default: preset.background,
      paper: preset.paper,
    },
    text: {
      primary: preset.text,
      secondary: preset.textSecondary,
    },
    divider: preset.divider,
    action: {
      hover: alpha(preset.primary, 0.06),
      selected: alpha(preset.primary, 0.1),
      focus: alpha(preset.primary, 0.14),
      disabledBackground: alpha(preset.textMuted, 0.14),
      disabled: alpha(preset.textMuted, 0.8),
    },
  },
  shape: {
    borderRadius: 8,
  },
  typography: {
    fontFamily:
      'Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif',
    h1: {
      fontSize: '1.5rem',
      fontWeight: 700,
      lineHeight: '2rem',
      letterSpacing: 0,
    },
    h2: {
      fontSize: '1.125rem',
      fontWeight: 700,
      lineHeight: '1.625rem',
      letterSpacing: 0,
    },
    h3: {
      fontSize: '1rem',
      fontWeight: 700,
      lineHeight: '1.375rem',
      letterSpacing: 0,
    },
    body1: {
      fontSize: '0.875rem',
      lineHeight: '1.25rem',
      letterSpacing: 0,
    },
    body2: {
      fontSize: '0.8125rem',
      lineHeight: '1.125rem',
      letterSpacing: 0,
    },
    caption: {
      fontSize: '0.75rem',
      lineHeight: '1rem',
      fontWeight: 500,
      letterSpacing: 0,
    },
    button: {
      textTransform: 'none',
      fontWeight: 700,
      fontSize: '0.8125rem',
      lineHeight: '1.125rem',
      letterSpacing: 0,
    },
  },
  components: {
    MuiCssBaseline: {
      styleOverrides: {
        body: {
          backgroundColor: preset.background,
          color: preset.text,
        },
        '::selection': {
          backgroundColor: alpha(preset.primaryLight, 0.35),
        },
      },
    },
    MuiAppBar: {
      styleOverrides: {
        root: {
          backgroundColor: preset.paper,
          boxShadow: 'none',
        },
      },
    },
    MuiButton: {
      styleOverrides: {
        root: {
          borderRadius: 8,
          minHeight: 40,
          boxShadow: 'none',
          '&.MuiButton-sizeSmall': {
            minHeight: 34,
          },
        },
        containedPrimary: {
          backgroundColor: preset.primary,
          color: preset.paper,
          '&:hover': {
            backgroundColor: preset.primaryDark,
            boxShadow: actionShadow,
          },
        },
        outlinedPrimary: {
          borderColor: alpha(preset.primary, 0.32),
          color: preset.primary,
          '&:hover': {
            borderColor: alpha(preset.primary, 0.58),
            backgroundColor: alpha(preset.primaryLight, 0.14),
          },
        },
        textPrimary: {
          color: preset.primary,
          '&:hover': {
            backgroundColor: alpha(preset.primaryLight, 0.12),
          },
        },
      },
    },
    MuiCard: {
      styleOverrides: {
        root: {
          borderRadius: 8,
          border: `1px solid ${preset.divider}`,
          backgroundColor: preset.paper,
          backgroundImage: 'none',
          boxShadow: surfaceShadow,
        },
      },
    },
    MuiPaper: {
      styleOverrides: {
        root: {
          backgroundImage: 'none',
        },
        elevation1: {
          boxShadow: surfaceShadow,
        },
        elevation2: {
          boxShadow: raisedShadow,
        },
      },
    },
    MuiChip: {
      styleOverrides: {
        root: {
          borderRadius: 6,
          fontWeight: 700,
        },
        colorPrimary: {
          backgroundColor: alpha(preset.primaryLight, 0.28),
          color: preset.primary,
        },
      },
    },
    MuiOutlinedInput: {
      styleOverrides: {
        root: {
          backgroundColor: preset.paper,
          '& .MuiOutlinedInput-notchedOutline': {
            borderColor: preset.dividerStrong,
          },
          '&:hover .MuiOutlinedInput-notchedOutline': {
            borderColor: alpha(preset.primary, 0.46),
          },
          '&.Mui-focused .MuiOutlinedInput-notchedOutline': {
            borderColor: preset.primary,
          },
        },
      },
    },
    MuiInputLabel: {
      styleOverrides: {
        root: {
          color: preset.textSecondary,
          '&.Mui-focused': {
            color: preset.primary,
          },
        },
      },
    },
    MuiTableCell: {
      styleOverrides: {
        root: {
          borderBottomColor: preset.divider,
        },
        head: {
          color: preset.text,
          fontWeight: 700,
          backgroundColor: preset.surfaceMuted,
        },
      },
    },
    MuiLink: {
      styleOverrides: {
        root: {
          color: preset.primary,
        },
      },
    },
  },
});
}

export const theme = createAppTheme('sage');
