// Every value points at a token in assets/css/main.css.
export default {
  darkMode: 'class',
  content: ['./components/**/*.vue', './layouts/**/*.vue', './pages/**/*.vue', './app.vue', './composables/**/*.ts', './utils/**/*.ts'],
  theme: {
    // The only four type sizes in the product.
    fontSize: {
      meta: ['13px', { lineHeight: '18px' }],
      body: ['16px', { lineHeight: '24px' }],
      section: ['20px', { lineHeight: '28px' }],
      title: ['36px', { lineHeight: '44px', letterSpacing: '-0.01em' }],
    },
    fontFamily: {
      sans: ['Geist', 'system-ui', '-apple-system', 'Segoe UI', 'sans-serif'],
    },
    extend: {
      colors: {
        bg: 'var(--bg)',
        card: 'var(--card)',
        sunk: 'var(--sunk)',
        ink: 'var(--ink)',
        muted: 'var(--muted)',
        line: 'var(--line)',
        accent: 'var(--accent)',
        'accent-text': 'var(--accent-text)',
      },
      borderRadius: {
        control: 'var(--r-control)',
        field: 'var(--r-field)',
        card: 'var(--r-card)',
      },
    },
  },
}
