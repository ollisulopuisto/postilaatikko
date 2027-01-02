// A colour token with Tailwind's opacity modifier (bg-primary/10).
const token = name => `color-mix(in srgb, var(${name}) calc(<alpha-value> * 100%), transparent)`

/** @type {import('tailwindcss').Config} */
export default {
  darkMode: 'class',
  content: [
    './src/**/*.{html,js,svelte,ts}',
    './index.html',
    // Extensions live outside frontend/. Their frontend assets need scanning
    // so Tailwind's JIT compiler emits the classes they use.
    '../extensions/**/frontend/**/*.{html,js,svelte,ts}',
  ],
  theme: {
    extend: {
      colors: {
        // Selkeä semantic tokens behind the shadcn class names (SELKEA-001).
        border: token('--border'),
        input: token('--border-strong'),
        ring: token('--focus-ring'),
        background: token('--surface-app'),
        foreground: token('--text'),
        // Text and outlines in the accent; fills are set in backgroundColor below.
        primary: { DEFAULT: token('--accent'), foreground: token('--text-on-accent-fill') },
        secondary: { DEFAULT: token('--surface-sunken'), foreground: token('--text') },
        destructive: { DEFAULT: token('--danger'), foreground: token('--text-on-danger') },
        muted: { DEFAULT: token('--surface-sunken'), foreground: token('--text-secondary') },
        accent: { DEFAULT: token('--surface-hover'), foreground: token('--text') },
        popover: { DEFAULT: token('--surface-raised'), foreground: token('--text') },
        card: { DEFAULT: token('--surface-panel'), foreground: token('--text') },
        // Semantic colors for email states
        unread: '#2563eb',
        starred: '#eab308',
        archived: '#6b7280',
      },
      // Accent and red as text: the darker (light themes) or lighter step that
      // reaches 4.5:1. The colours above are for outlines and large shapes.
      textColor: {
        primary: { DEFAULT: token('--accent-text'), foreground: token('--text-on-accent-fill') },
        destructive: { DEFAULT: token('--danger-text'), foreground: token('--text-on-danger') },
      },
      backgroundColor: { primary: { DEFAULT: token('--accent-fill'), foreground: token('--text-on-accent-fill') } },
      // Selkeä scales (step 2): corners and shadows are tokens from
      // src/themes/selkea-tokens-vars.css. sm/md keep today's sizes; lg grows
      // 8 -> 10 px, xl/2xl settle on lg. shadow-sm and shadow stay Tailwind's
      // hairlines: Selkeä has no small elevation (asked of Kuulas).
      borderRadius: {
        xs: 'var(--radius-xs)',
        sm: 'var(--radius-sm)',
        DEFAULT: 'var(--radius-sm)',
        md: 'var(--radius-md)',
        lg: 'var(--radius-lg)',
        xl: 'var(--radius-lg)',
        '2xl': 'var(--radius-lg)',
        full: 'var(--radius-pill)',
      },
      boxShadow: {
        md: 'var(--shadow-raised)',
        lg: 'var(--shadow-raised)',
        xl: 'var(--shadow-raised)',
        '2xl': 'var(--shadow-dialog)',
      },
      // The system font only (Selkeä, owner 2026-12-12).
      fontFamily: { sans: 'var(--font-ui)', mono: 'var(--font-mono)' },
      fontSize: {
        '2xs': ['0.625rem', { lineHeight: '0.75rem' }],
      },
      spacing: {
        '18': '4.5rem',
        '88': '22rem',
        '128': '32rem',
      },
      animation: {
        'fade-in': 'fadeIn 150ms ease-out',
        'slide-up': 'slideUp 150ms ease-out',
        'slide-down': 'slideDown 150ms ease-out',
      },
      keyframes: {
        fadeIn: {
          '0%': { opacity: '0' },
          '100%': { opacity: '1' },
        },
        slideUp: {
          '0%': { opacity: '0', transform: 'translateY(4px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' },
        },
        slideDown: {
          '0%': { opacity: '0', transform: 'translateY(-4px)' },
          '100%': { opacity: '1', transform: 'translateY(0)' },
        },
      },
    },
  },
  plugins: [
    require('@tailwindcss/typography'),
  ],
}
