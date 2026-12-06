import { useState } from 'react';
import { DownloadOutlined } from '@ant-design/icons';
import { Button, Card, Result } from 'antd';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/extensions/nebula.ts';

type InstallProps = {
  setIsLocked: (isLocked: boolean) => void;
  onSuccess: () => void;
};

export const Install = ({ setIsLocked, onSuccess }: InstallProps) => {
  const { t } = useTranslation();

  const [isInstalling, setIsInstalling] = useState(false);
  const [isFailed, setIsFailed] = useState(false);

  function install() {
    if (isInstalling) return;
    setIsInstalling(true);
    setIsFailed(false);
    setIsLocked(true);

    api
      .install()
      .then((rsp) => {
        if (rsp.code !== 0) {
          setIsFailed(true);
          return;
        }
        onSuccess();
      })
      .catch(() => setIsFailed(true))
      .finally(() => {
        setIsInstalling(false);
        setIsLocked(false);
      });
  }

  return (
    <Card>
      <Result
        status={isFailed ? 'warning' : undefined}
        icon={isFailed ? undefined : <DownloadOutlined />}
        subTitle={isFailed ? t('settings.nebula.installFailed') : t('settings.nebula.notInstall')}
        extra={
          <Button type="primary" loading={isInstalling} onClick={install}>
            {isInstalling ? t('settings.nebula.installing') : t('settings.nebula.install')}
          </Button>
        }
      />
    </Card>
  );
};
