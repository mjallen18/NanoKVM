export type Status = {
  installed: boolean;
  configured: boolean;
  running: boolean;
  autostart: boolean;
  ip: string;
  lighthouseReachable: boolean;
  version: string;
};
