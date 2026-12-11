// Every value points at a token in assets/css/main.css.
export default {
  darkMode: 'class',
  content: ['./app/{components,layouts,pages,composables,utils}/**/*.{vue,ts}', './app/app.vue'],
  theme: {
    // The only four type sizes in the product; values live in main.css tokens.
    fontSize: {
      meta: ['var(--fs-meta)', { lineHeight: 'var(--lh-meta)' }],
      body: ['var(--fs-body)', { lineHeight: 'var(--lh-body)' }],
      section: ['var(--fs-section)', { lineHeight: 'var(--lh-section)' }],
      title: ['var(--fs-title)', { lineHeight: 'var(--lh-title)', letterSpacing: '-0.01em' }],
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
