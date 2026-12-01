const reference = document.getElementById('reference')
if (window.Scalar?.createApiReference) {
  reference.replaceChildren()
  window.Scalar.createApiReference('#reference', {
    url: '/api/openapi.yaml',
    theme: 'default',
    layout: 'modern',
    forceDarkModeState: 'dark',
    hideDarkModeToggle: true,
    hideClientButton: true,
    hideTestRequestButton: true,
    showDeveloperTools: 'never',
    agent: { disabled: true },
    persistAuth: false,
    telemetry: false,
    withDefaultFonts: false,
    defaultHttpClient: { targetKey: 'shell', clientKey: 'curl' },
  })
} else {
  reference.querySelector('.docs-fallback').firstChild.textContent = 'Интерактивный справочник недоступен. '
}
