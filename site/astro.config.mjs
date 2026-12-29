import starlight from '@astrojs/starlight';
import { defineConfig } from 'astro/config';

const base = '/MUM';
const page = (slug) => `guide/${slug}`;

export default defineConfig({
  site: 'https://mrrobotjs.github.io',
  base,
  trailingSlash: 'always',
  redirects: { '/guide': `${base}/guide/install/` },
  integrations: [
    starlight({
      title: 'MUM',
      description: 'How to set up and use MUM, the app that looks after the people on your media servers.',
      logo: { src: './src/assets/mum.png', alt: '' },
      favicon: '/favicon.png',
      expressiveCode: { themes: ['github-dark-default'], styleOverrides: { codeBackground: '#141a2e', borderColor: '#313b57', borderRadius: '12px' } },
      customCss: ['@fontsource-variable/schibsted-grotesk/index.css', './src/styles/guide.css'],
      social: [
        { icon: 'github', label: 'GitHub', href: 'https://github.com/MrRobotjs/MUM' },
        { icon: 'discord', label: 'Discord', href: 'https://discord.gg/QGHQWpGNgX' },
      ],
      editLink: { baseUrl: 'https://github.com/MrRobotjs/MUM/edit/main/site/' },
      sidebar: [
        { label: 'Get started', items: ['install', 'first-setup', 'first-invite', 'add-a-server', 'open-to-others', 'backup-and-update'].map(page) },
        { label: 'Your people', items: ['invite', 'link-accounts', 'change-access', 'roles', 'profiles', 'authenticator-app', 'inactive-people'].map(page) },
        { label: 'Watching', items: ['streams', 'history-and-graphs', 'old-history', 'notifications', 'discord-notifications', 'discord-bot'].map(page) },
        { label: 'Requests', items: ['discover', 'approve-requests', 'request-limits', 'issues', 'import-from-seerr'].map(page) },
        { label: 'Arr apps', items: ['connect-arr-apps', 'keep-searching', 'stuck-downloads'].map(page) },
        { label: 'Subscriptions', items: ['make-a-plan', 'stripe', 'missed-payments'].map(page) },
        { label: 'Scenarios', items: ['family', 'discord-community', 'free-trial', 'move-servers'].map(page) },
        { label: 'Help', items: ['common-problems', 'locked-out', 'startup-options', 'privacy-and-security'].map(page) },
      ],
    }),
  ],
});
