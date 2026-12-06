import { useRef, useState } from 'react';
import { Button, Input } from 'antd';
import { useTranslation } from 'react-i18next';

import * as api from '@/api/extensions/nebula.ts';

type ConfigProps = {
  // warning is set when the config was saved but needs the user's attention.
  onSuccess: (warning?: string) => void;
  onCancel?: () => void;
};

// The saved config holds the host's private key, so this editor always starts
// empty: the backend never returns the file.
export const Config = ({ onSuccess, onCancel }: ConfigProps) => {
  const { t } = useTranslation();

  const [text, setText] = useState('');
  const [isSaving, setIsSaving] = useState(false);
  const [testErr, setTestErr] = useState('');
  const [errMsg, setErrMsg] = useState('');
  const fileRef = useRef<HTMLInputElement>(null);

  function loadFile(e: React.ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    file.text().then(setText);
  }

  function save() {
    if (isSaving || !text.trim()) return;
    setIsSaving(true);
    setTestErr('');
    setErrMsg('');

    api
      .setConfig(text)
      .then((rsp) => {
        if (rsp.code === -2) {
          setTestErr(rsp.msg);
          return;
        }
        if (rsp.code === -3) {
          setText('');
          onSuccess(t('settings.nebula.restartFailed'));
          return;
        }
        if (rsp.code !== 0) {
          setErrMsg(rsp.msg);
          return;
        }

        setText('');
        onSuccess();
      })
      .catch((err) => setErrMsg(err?.message || 'Failed to save config'))
      .finally(() => setIsSaving(false));
  }

  return (
    <div className="flex flex-col space-y-3 pt-3">
      <span>{t('settings.nebula.configTitle')}</span>
      <span className="text-sm text-neutral-500">{t('settings.nebula.configHint')}</span>

      <Input.TextArea
        value={text}
        onChange={(e) => setText(e.target.value)}
        autoSize={{ minRows: 8, maxRows: 16 }}
        className="font-mono text-xs"
        spellCheck={false}
        autoComplete="off"
        placeholder="pki:&#10;  ca: |&#10;  ..."
      />

      {testErr && (
        <pre className="max-h-40 overflow-auto whitespace-pre-wrap rounded bg-neutral-800 p-2 font-mono text-xs text-red-400">
          {testErr}
        </pre>
      )}

      <div className="flex justify-end space-x-2">
        <input ref={fileRef} type="file" accept=".yml,.yaml,text/yaml" hidden onChange={loadFile} />
        {onCancel && <Button onClick={onCancel}>{t('settings.nebula.cancel')}</Button>}
        <Button onClick={() => fileRef.current?.click()}>{t('settings.nebula.loadFile')}</Button>
        <Button type="primary" loading={isSaving} disabled={!text.trim()} onClick={save}>
          {t('settings.nebula.save')}
        </Button>
      </div>

      {errMsg && <span className="text-red-500">{errMsg}</span>}
    </div>
  );
};
