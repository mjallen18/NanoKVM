import { Popover } from 'antd';
import { EllipsisIcon } from 'lucide-react';
import { useTranslation } from 'react-i18next';

import type { Status } from './types.ts';
import { Uninstall } from './uninstall.tsx';

type HeaderProps = {
  status: Status | undefined;
  onSuccess: () => void;
};

export const Header = ({ status, onSuccess }: HeaderProps) => {
  const { t } = useTranslation();

  return (
    <div className="flex items-center justify-between">
      <div className="flex flex-col">
        <span className="text-base">{t('settings.nebula.title')}</span>
        <span className="text-xs text-neutral-500">{t('settings.nebula.description')}</span>
      </div>

      {status?.installed && (
        <Popover
          content={
            <div className="flex min-w-[200px] flex-col">
              <Uninstall onSuccess={onSuccess} />
            </div>
          }
          placement="bottom"
          trigger="click"
        >
          <div className="flex cursor-pointer rounded p-1 text-white hover:bg-neutral-700/50">
            <EllipsisIcon size={18} />
          </div>
        </Popover>
      )}
    </div>
  );
};
