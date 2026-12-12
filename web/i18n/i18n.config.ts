// Réglages de vue-i18n : la forme du pluriel. Le français met le singulier pour 0 et 1 (« 0 domaine », « 1 domaine »).
export default defineI18nConfig(() => ({
  legacy: false,
  fallbackLocale: 'en',
  pluralRules: {
    fr: (choice: number, choicesLength: number) => (choicesLength === 2 ? (choice < 2 ? 0 : 1) : choice === 0 ? 0 : choice === 1 ? 1 : 2),
  },
}))
