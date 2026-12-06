import { http, HttpResponse } from 'msw';
import { setupWorker } from 'msw/browser';

let isLoggedIn = false;

// Walks Settings -> Nebula through every state. A config containing "bad"
// fails validation like `nebula -test` would; one containing "restartfail"
// saved while running makes the restart fail.
const nebula = {
  installed: false,
  configured: false,
  running: false,
  autostart: false
};
const ok = () => HttpResponse.json({ code: 0, msg: 'success' });

export const handlers = [
  http.get('/api/extensions/nebula/status', () =>
    HttpResponse.json({
      code: 0,
      data: {
        ...nebula,
        ip: nebula.running ? '10.1.1.20' : '',
        lighthouseReachable: nebula.running,
        version: nebula.installed ? '1.9.7' : ''
      }
    })
  ),
  http.post('/api/extensions/nebula/install', () => {
    nebula.installed = true;
    return ok();
  }),
  http.post('/api/extensions/nebula/uninstall', () => {
    Object.assign(nebula, {
      installed: false,
      configured: false,
      running: false,
      autostart: false
    });
    return ok();
  }),
  http.post('/api/extensions/nebula/config', async ({ request }) => {
    const { config } = (await request.json()) as { config: string };
    if (config.includes('bad')) {
      return HttpResponse.json({
        code: -2,
        msg: 'level=error msg="Failed to load config" error="no pki.ca path or PEM data provided"'
      });
    }
    nebula.configured = true;
    if (config.includes('restartfail') && nebula.running) {
      nebula.running = false;
      return HttpResponse.json({ code: -3, msg: 'saved, but restart failed' });
    }
    return ok();
  }),
  http.post('/api/extensions/nebula/start', () => {
    Object.assign(nebula, { running: true, autostart: true });
    return ok();
  }),
  http.post('/api/extensions/nebula/stop', () => {
    nebula.running = false;
    return ok();
  }),
  http.post('/api/extensions/nebula/restart', () => ok()),
  http.post('/api/extensions/nebula/autostart', async ({ request }) => {
    nebula.autostart = ((await request.json()) as { enabled: boolean }).enabled;
    return ok();
  }),
  http.post('/api/auth/login', () => {
    isLoggedIn = true;
    return HttpResponse.json({
      code: 0,
      data: {}
    });
  }),
  http.get('/api/auth/account', () => {
    if (!isLoggedIn) {
      return HttpResponse.json('unauthorized', { status: 401 });
    }
    return HttpResponse.json({
      code: 0,
      data: { username: 'admin', role: 'admin', permissions: [] }
    });
  }),
  http.post('/api/auth/logout', () => {
    isLoggedIn = false;
    return HttpResponse.json({ code: 0 });
  }),
  http.get('/api/auth/users', () => {
    return HttpResponse.json({
      code: 0,
      data: {
        users: [
          {
            username: 'admin',
            role: 'admin',
            enabled: true,
            permissions: [],
            systemAccount: true
          },
          {
            username: 'watermeko',
            role: 'user',
            enabled: true,
            permissions: ['console.view', 'console.control', 'power']
          },
          {
            username: 'test',
            role: 'user',
            enabled: false,
            permissions: ['console.view']
          }
        ]
      }
    });
  }),
  http.get('/api/auth/permissions', () => {
    return HttpResponse.json({
      code: 0,
      data: {
        permissions: [
          { id: 'console.view', group: 'console', risk: 'info' },
          {
            id: 'console.control',
            group: 'console',
            risk: 'info',
            implies: ['console.view']
          },
          { id: 'power', group: 'target', risk: 'info', implies: ['console.view'] },
          {
            id: 'medium.attach',
            group: 'target',
            risk: 'info',
            implies: ['library.read']
          },
          { id: 'library.read', group: 'library', risk: 'info' },
          {
            id: 'library.write',
            group: 'library',
            risk: 'info',
            implies: ['library.read']
          },
          { id: 'terminal', group: 'host', risk: 'warn' },
          { id: 'device', group: 'host', risk: 'info', implies: ['console.view'] },
          { id: 'network', group: 'host', risk: 'info', implies: ['console.view'] },
          { id: 'update', group: 'host', risk: 'warn', implies: ['console.view'] },
          { id: 'mcp', group: 'services', risk: 'warn', implies: ['console.view'] },
          { id: 'tailscale', group: 'services', risk: 'info', implies: ['console.view'] },
          { id: 'nebula', group: 'services', risk: 'info', implies: ['console.view'] },
          { id: 'ai', group: 'services', risk: 'warn', implies: ['console.view'] }
        ]
      }
    });
  })
];
export const worker = setupWorker(...handlers);
