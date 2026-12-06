import { useState } from 'react';
import { Button, Divider, Switch, Tag } from 'antd';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/extensions/nebula.ts';

import type { Status } from './types.ts';

type RunProps = {
  status: Status;
  onChange: () => void;
  onReplace: () => void;
};

type Busy = '' | 'start' | 'stop' | 'restart' | 'autostart';

export const Run = ({ status, onChange, onReplace }: RunProps) => {
  const { t } = useTranslation();

  const [busy, setBusy] = useState<Busy>('');
  const [errMsg, setErrMsg] = useState('');

  function run(kind: Busy, action: () => Promise<{ code: number; msg: string }>) {
    if (busy !== '') return;
    setBusy(kind);
    setErrMsg('');

    action()
      .then((rsp) => {
        if (rsp.code !== 0) setErrMsg(rsp.msg);
      })
      .catch((err) => setErrMsg(err?.message || 'Request failed'))
      .finally(() => {
        setBusy('');
        onChange();
      });
  }

  return (
    <div className="flex flex-col space-y-5 pt-5">
      <div className="flex justify-between">
        <span>{t('settings.nebula.state')}</span>
        {status.running ? (
          <Tag color="green">{t('settings.nebula.running')}</Tag>
        ) : (
          <Tag>{t('settings.nebula.stopped')}</Tag>
        )}
      </div>

      <div className="flex justify-between">
        <span>{t('settings.nebula.ip')}</span>
        <span className="font-mono">{status.ip || '-'}</span>
      </div>

      <div className="flex justify-between">
        <span>{t('settings.nebula.lighthouse')}</span>
        {!status.running ? (
          <span>-</span>
        ) : status.lighthouseReachable ? (
          <Tag color="green">{t('settings.nebula.lighthouseOk')}</Tag>
        ) : (
          <Tag color="red">{t('settings.nebula.lighthouseFail')}</Tag>
        )}
      </div>

      <div className="flex justify-between">
        <span>{t('settings.nebula.version')}</span>
        <span className="font-mono">{status.version || '-'}</span>
      </div>

      <div className="flex justify-between">
        <span>{t('settings.nebula.autostart')}</span>
        <Switch
          checked={status.autostart}
          loading={busy === 'autostart'}
          onChange={(checked) => run('autostart', () => api.setAutostart(checked))}
        />
      </div>

      <Divider />

      <div className="flex flex-wrap justify-center gap-2">
        {status.running ? (
          <>
            <Button loading={busy === 'restart'} onClick={() => run('restart', api.restart)}>
              {t('settings.nebula.restart')}
            </Button>
            <Button danger loading={busy === 'stop'} onClick={() => run('stop', api.stop)}>
              {t('settings.nebula.stop')}
            </Button>
          </>
        ) : (
          <Button type="primary" loading={busy === 'start'} onClick={() => run('start', api.start)}>
            {t('settings.nebula.start')}
          </Button>
        )}
        <Button onClick={onReplace}>{t('settings.nebula.replaceConfig')}</Button>
      </div>

      {errMsg && <span className="text-red-500">{errMsg}</span>}
    </div>
  );
};
