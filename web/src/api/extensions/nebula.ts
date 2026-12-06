import { http } from '@/lib/http.ts';

// install nebula
export function install() {
  return http.post('/api/extensions/nebula/install');
}

// uninstall nebula
export function uninstall() {
  return http.post('/api/extensions/nebula/uninstall');
}

// get nebula status
export function getStatus() {
  return http.get('/api/extensions/nebula/status');
}

// get config summary (the config itself is never returned)
export function getConfig() {
  return http.get('/api/extensions/nebula/config');
}

// validate and save config
export function setConfig(config: string) {
  return http.post('/api/extensions/nebula/config', { config });
}

// start nebula
export function start() {
  return http.post('/api/extensions/nebula/start');
}

// stop nebula
export function stop() {
  return http.post('/api/extensions/nebula/stop');
}

// restart nebula
export function restart() {
  return http.post('/api/extensions/nebula/restart');
}

// toggle start at boot
export function setAutostart(enabled: boolean) {
  return http.post('/api/extensions/nebula/autostart', { enabled });
}
