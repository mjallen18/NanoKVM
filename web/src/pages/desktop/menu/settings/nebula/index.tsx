import { useEffect, useRef, useState } from 'react';
import { Divider } from 'antd';
import { LoaderCircleIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/extensions/nebula.ts';

import { Config } from './config.tsx';
import { Header } from './header.tsx';
import { Install } from './install.tsx';
import { Run } from './run.tsx';
import type { Status } from './types.ts';

type NebulaProps = {
  setIsLocked: (isLocked: boolean) => void;
};

const POLL_INTERVAL = 3000;

export const Nebula = ({ setIsLocked }: NebulaProps) => {
  const { t } = useTranslation();

  const [status, setStatus] = useState<Status>();
  const [isReplacing, setIsReplacing] = useState(false);
  const [errMsg, setErrMsg] = useState('');
  const [notice, setNotice] = useState('');
  const inFlight = useRef(false);

  useEffect(() => {
    getStatus();
    const timer = setInterval(getStatus, POLL_INTERVAL);
    return () => clearInterval(timer);
  }, []);

  function getStatus() {
    if (inFlight.current) return;
    inFlight.current = true;

    api
      .getStatus()
      .then((rsp) => {
        if (rsp.code !== 0) {
          setErrMsg(rsp.msg);
          return;
        }

        setErrMsg('');
        setStatus(rsp.data);
      })
      .catch((err) => {
        setErrMsg(err?.message || 'Failed to get status');
      })
      .finally(() => {
        inFlight.current = false;
      });
  }

  function onConfigSaved(warning?: string) {
    setNotice(warning ?? '');
    setIsReplacing(false);
    getStatus();
  }

  function replaceConfig() {
    setNotice('');
    setIsReplacing(true);
  }

  return (
    <>
      <Header status={status} onSuccess={getStatus} />
      <Divider className="opacity-50" />

      {!status ? (
        <div className="flex w-full items-center justify-center space-x-2 pt-5 text-neutral-500">
          <LoaderCircleIcon className="animate-spin" size={18} />
          <span>{t('settings.nebula.loading')}</span>
        </div>
      ) : (
        <>
          {!status.installed && <Install setIsLocked={setIsLocked} onSuccess={getStatus} />}

          {status.installed && (!status.configured || isReplacing) && (
            <Config
              onSuccess={onConfigSaved}
              onCancel={status.configured ? () => setIsReplacing(false) : undefined}
            />
          )}

          {status.installed && status.configured && !isReplacing && (
            <>
              {notice && <div className="pt-5 text-amber-500">{notice}</div>}
              <Run status={status} onChange={getStatus} onReplace={replaceConfig} />
            </>
          )}
        </>
      )}

      {errMsg && <div className="pt-5 text-red-500">{errMsg}</div>}
    </>
  );
};
