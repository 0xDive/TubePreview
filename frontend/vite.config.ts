import { readFileSync } from 'node:fs'
import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import previewSize from '../internal/domain/preview.json' with { type: 'json' }

export default defineConfig(({ mode }) => {
  const configured = loadEnv(mode, process.cwd(), 'VITE_').VITE_PUBLIC_ORIGIN || 'https://tubepreview.godive.dev'
  const site = new URL(configured)
  if (site.protocol !== 'https:' || ![site.origin, site.origin + '/'].includes(configured)) {
    throw new Error('VITE_PUBLIC_ORIGIN must be an HTTPS origin')
  }
  const origin = site.origin
  const publicPages = ['/', '/privacy/', '/terms/']
  const header = new URL('./src/site-header.html', import.meta.url)
  const footer = new URL('./src/site-footer.html', import.meta.url)
  return {
    plugins: [vue(), {
      name: 'public-home',
      transformIndexHtml: html => html
        .replaceAll('__SITE_ORIGIN__', origin)
        .replaceAll('__PREVIEW_SIZE__', `${previewSize.width} × ${previewSize.height}`)
        .replace('<!-- site-header -->', () => readFileSync(header, 'utf8'))
        .replace('<!-- site-footer -->', () => readFileSync(footer, 'utf8')),
      generateBundle() {
        this.emitFile({ type: 'asset', fileName: 'robots.txt', source: `User-agent: *\nAllow: /\nDisallow: /api/\nDisallow: /studio/\nDisallow: /healthz\nSitemap: ${origin}/sitemap.xml\n` })
        this.emitFile({ type: 'asset', fileName: 'sitemap.xml', source: `<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">${publicPages.map(path => `<url><loc>${origin}${path}</loc></url>`).join('')}</urlset>` })
      },
    }],
    build: { rollupOptions: { input: { home: 'index.html', studio: 'studio/index.html', privacy: 'privacy/index.html', terms: 'terms/index.html' } } },
    server: { host: '127.0.0.1', proxy: { '/api': 'http://127.0.0.1:8080', '/healthz': 'http://127.0.0.1:8080' } },
  }
})
