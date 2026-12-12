// @ts-check
import withNuxt from './.nuxt/eslint.config.mjs'

export default withNuxt(
  // A composable that runs its callback at once crashes on a const declared below it.
  { rules: { 'no-use-before-define': ['error', { functions: false, classes: true, variables: true }] } },
)
