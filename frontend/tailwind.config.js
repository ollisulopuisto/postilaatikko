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
        primary: { DEFAULT: token('--accent'), foreground: token('--text-on-accent') },
        secondary: { DEFAULT: token('--surface-sunken'), foreground: token('--text') },
        destructive: { DEFAULT: token('--danger'), foreground: token('--app-text-on-danger') },
        muted: { DEFAULT: token('--surface-sunken'), foreground: token('--text-secondary') },
        accent: { DEFAULT: token('--surface-hover'), foreground: token('--text') },
        popover: { DEFAULT: token('--surface-raised'), foreground: token('--text') },
        card: { DEFAULT: token('--surface-panel'), foreground: token('--text') },
        // Semantic colors for email states
        unread: '#2563eb',
        starred: '#eab308',
        archived: '#6b7280',
      },
      borderRadius: {
        lg: 'var(--radius)',
        md: 'calc(var(--radius) - 2px)',
        sm: 'calc(var(--radius) - 4px)',
      },
      fontFamily: {
        sans: [
          'Inter',
          'system-ui',
          '-apple-system',
          'BlinkMacSystemFont',
          'Segoe UI',
          'Roboto',
          'Helvetica Neue',
          'Arial',
          'sans-serif',
        ],
        mono: [
          'ui-monospace',
          'SFMono-Regular',
          'Menlo',
          'Monaco',
          'Consolas',
          'Liberation Mono',
          'Courier New',
          'monospace',
        ],
      },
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
