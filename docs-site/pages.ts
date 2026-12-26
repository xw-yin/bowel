/**
 * The documentation's pages, in the order the sidebar lists them, under
 * their sections. This is the one list to change when a page is added.
 *
 * A page is a Markdown file in docs/, written once per language beside each
 * other: `src: 'docs/guide/faq'` is docs/guide/faq.md in English and
 * docs/guide/faq.zh-CN.md in Chinese. A page with one language only is shown
 * in it on both sites, with a line saying so. `slug` is its address:
 * /docs/<slug>/ in Chinese and /en/docs/<slug>/ in English; the first page
 * (slug '') is /docs/ itself.
 */
export const SECTIONS: Section[] = [
  {
    title: { zh: '使用指南', en: 'Guide' },
    pages: [
      { slug: '', src: 'docs/guide/README' },
      { slug: 'install', src: 'docs/guide/install' },
      { slug: 'providers', src: 'docs/guide/providers' },
      { slug: 'routes', src: 'docs/guide/routes' },
      { slug: 'activity', src: 'docs/guide/activity' },
      { slug: 'takeover', src: 'docs/guide/takeover' },
      { slug: 'settings', src: 'docs/guide/settings' },
      { slug: 'headscale', src: 'docs/guide/headscale' },
      { slug: 'android', src: 'docs/guide/android' },
      { slug: 'chain', src: 'docs/guide/chain' },
      { slug: 'share', src: 'docs/guide/share' },
      { slug: 'limits', src: 'docs/guide/limits' },
      { slug: 'faq', src: 'docs/guide/faq' },
      { slug: 'troubleshooting', src: 'docs/guide/troubleshooting' },
      { slug: 'support', src: 'docs/guide/support' },
      { slug: 'privacy', src: 'docs/guide/privacy' },
    ],
  },
  {
    title: { zh: '参考', en: 'Reference' },
    pages: [
      { slug: 'cli', src: 'docs/cli' },
      { slug: 'gateway', src: 'docs/gateway' },
    ],
  },
];

export interface Section {
  title: { zh: string; en: string };
  pages: { slug: string; src: string }[];
}
